// SPDX-License-Identifier: MIT
// Minimal XDP ingress classifier. It reads headers only and never changes packets.
typedef unsigned char u8;
typedef unsigned short u16;
typedef unsigned int u32;
typedef unsigned long long u64;

#define SEC(x) __attribute__((section(x), used))
#define INLINE static __inline __attribute__((always_inline))
#define MAP_INT(name, value) int (*name)[value]
#define MAP_TYPE(name, value) value *name
#define HASH 1
#define ARRAY 2
#define PERCPU_ARRAY 6
#define LRU_HASH 9
#define NOEXIST 1
#define XDP_DROP 1
#define XDP_PASS 2

struct xdp_md {
    u32 data;
    u32 data_end;
};

struct address {
    u32 words[4];
};

struct limits {
    u32 syn_source;
    u32 syn_total;
    u32 udp_source;
    u32 udp_total;
    u32 icmp_source;
    u32 icmp_total;
    u32 scan_targets;
};

struct source_key {
    struct address address;
    u32 family;
    u32 kind;
};

struct target_key {
    struct address source;
    struct address destination;
    u32 family;
    u32 port;
};

enum reason { SYN, UDP, ICMP, SCAN, CONNECTION, REASON_COUNT };

struct {
    MAP_INT(type, HASH);
    MAP_INT(max_entries, 1);
    MAP_TYPE(key, u32);
    MAP_TYPE(value, struct limits);
} configuration SEC(".maps");

struct {
    MAP_INT(type, ARRAY);
    MAP_INT(max_entries, 3);
    MAP_TYPE(key, u32);
    MAP_TYPE(value, u64);
} aggregate SEC(".maps");

struct {
    MAP_INT(type, LRU_HASH);
    MAP_INT(max_entries, 32768);
    MAP_TYPE(key, struct source_key);
    MAP_TYPE(value, u64);
} sources SEC(".maps");

struct {
    MAP_INT(type, LRU_HASH);
    MAP_INT(max_entries, 65536);
    MAP_TYPE(key, struct target_key);
    MAP_TYPE(value, u32);
} targets SEC(".maps");

struct {
    MAP_INT(type, PERCPU_ARRAY);
    MAP_INT(max_entries, REASON_COUNT);
    MAP_TYPE(key, u32);
    MAP_TYPE(value, u64);
} drops SEC(".maps");

static void *(*map_lookup)(void *, const void *) = (void *)1;
static long (*map_update)(void *, const void *, const void *, u64) = (void *)2;
static u64 (*now_ns)(void) = (void *)5;

INLINE u16 read16(const u8 *p) {
    return ((u16)p[0] << 8) | p[1];
}

INLINE int drop(u32 reason) {
    u64 *count = map_lookup(&drops, &reason);
    if (count)
        *count += 1;
    return XDP_DROP;
}

// The counter packs a monotonic second and a packet count into one atomic word.
INLINE int above_limit(u64 *slot, u32 second, u32 limit) {
    if (!slot || !limit)
        return 0;
    #pragma unroll
    for (int attempt = 0; attempt < 4; attempt++) {
        u64 previous = *(volatile u64 *)slot;
        u32 count = previous >> 32 == second ? (u32)previous : 0;
        if (count >= limit)
            return 1;
        u64 next = ((u64)second << 32) | (count + 1);
        if (__sync_val_compare_and_swap(slot, previous, next) == previous)
            return 0;
    }
    return 0;
}

INLINE u64 *source_slot(struct source_key *key) {
    u64 *slot = map_lookup(&sources, key);
    if (!slot) {
        u64 zero = 0;
        map_update(&sources, key, &zero, NOEXIST);
        slot = map_lookup(&sources, key);
    }
    return slot;
}

INLINE int scan_limit(struct source_key *key, const struct address *destination,
                      u32 port, u32 second, u32 limit) {
    if (!limit)
        return 0;
    key->kind = SCAN;
    u64 *slot = source_slot(key);
    if (!slot)
        return 0;
    u64 current = *(volatile u64 *)slot;
    if (current >> 32 == second && (u32)current > limit)
        return 1;
    struct target_key target = {
        .source = key->address, .destination = *destination,
        .family = key->family, .port = port,
    };
    u32 *seen = map_lookup(&targets, &target);
    if (!seen) {
        if (map_update(&targets, &target, &second, NOEXIST))
            return 0;
    } else {
        u32 old = *(volatile u32 *)seen;
        if (old == second || __sync_val_compare_and_swap(seen, old, second) != old)
            return 0;
    }
    // Record one extra distinct target so later probes in the same window stay blocked.
    return above_limit(slot, second, limit + 1) ||
           ((*(volatile u64 *)slot >> 32 == second) && (u32)*(volatile u64 *)slot > limit);
}

INLINE int classify(const u8 *transport, const u8 *end, u8 protocol, int fragment, u32 family,
                    u32 *kind, u32 *port) {
    if (protocol == 6) {
        if (fragment || transport + 20 > end || (transport[13] & 0x12) != 0x02)
            return 0;
        *kind = SYN;
        *port = read16(transport + 2);
        return 1;
    }
    if (protocol == 17) {
        *kind = UDP;
        return 1;
    }
    if (!fragment && transport + 8 <= end &&
        ((family == 4 && protocol == 1 && (transport[0] == 0 || transport[0] == 8)) ||
         (family == 6 && protocol == 58 && (transport[0] == 128 || transport[0] == 129)))) {
        *kind = ICMP;
        return 1;
    }
    return 0;
}

SEC("xdp")
int hostrule_guard(struct xdp_md *ctx) {
    const u8 *data = (const u8 *)(u64)ctx->data;
    const u8 *end = (const u8 *)(u64)ctx->data_end;
    if (data + 14 > end)
        return XDP_PASS;
    u16 ether = read16(data + 12);
    const u8 *ip = data + 14;
    #pragma unroll
    for (int tag = 0; tag < 2; tag++) {
        if (ether != 0x8100 && ether != 0x88a8)
            break;
        if (ip + 4 > end)
            return XDP_PASS;
        ether = read16(ip + 2);
        ip += 4;
    }

    struct source_key key = {};
    struct address destination = {};
    u8 protocol;
    int fragment = 0;
    const u8 *transport;
    if (ether == 0x0800) {
        if (ip + 20 > end || (ip[0] >> 4) != 4)
            return XDP_PASS;
        u32 size = (ip[0] & 15) * 4;
        if (size < 20 || read16(ip + 2) < size || ip + size > end)
            return XDP_PASS;
        fragment = (read16(ip + 6) & 0x1fff) != 0;
        key.family = 4;
        __builtin_memcpy(&key.address, ip + 12, 4);
        __builtin_memcpy(&destination, ip + 16, 4);
        protocol = ip[9];
        transport = ip + size;
    } else if (ether == 0x86dd) {
        if (ip + 40 > end || (ip[0] >> 4) != 6)
            return XDP_PASS;
        key.family = 6;
        __builtin_memcpy(&key.address, ip + 8, 16);
        __builtin_memcpy(&destination, ip + 24, 16);
        protocol = ip[6];
        transport = ip + 40;
        #pragma clang loop unroll(disable)
        for (int extension = 0; extension < 4; extension++) {
            if (protocol == 44) {
                if (transport + 8 > end)
                    return XDP_PASS;
                fragment = (read16(transport + 2) & 0xfff8) != 0;
                protocol = transport[0];
                transport += 8;
                if (fragment)
                    break;
            } else if (protocol == 0 || protocol == 43 || protocol == 60 || protocol == 51) {
                if (transport + 2 > end)
                    return XDP_PASS;
                u32 size = protocol == 51 ? (transport[1] + 2) * 4 : (transport[1] + 1) * 8;
                protocol = transport[0];
                transport += size;
                if (transport > end)
                    return XDP_PASS;
            } else {
                break;
            }
        }
    } else {
        return XDP_PASS;
    }

    u32 kind, port = 0;
    if (!classify(transport, end, protocol, fragment, key.family, &kind, &port))
        return XDP_PASS;
    u32 zero = 0;
    struct limits *config = map_lookup(&configuration, &zero);
    if (!config)
        return XDP_PASS;

    u32 source, total;
    if (kind == SYN) {
        source = config->syn_source; total = config->syn_total;
    } else if (kind == UDP) {
        source = config->udp_source; total = config->udp_total;
    } else {
        source = config->icmp_source; total = config->icmp_total;
    }
    u32 second = (u32)(now_ns() / 1000000000ULL);
    key.kind = kind;
    if (kind == SYN && config->scan_targets && scan_limit(&key, &destination, port, second, config->scan_targets))
        return drop(SCAN);
    key.kind = kind;
    if (source && above_limit(source_slot(&key), second, source))
        return drop(kind);
    if (total && above_limit(map_lookup(&aggregate, &kind), second, total))
        return drop(kind == SYN ? CONNECTION : kind);
    return XDP_PASS;
}

char _license[] SEC("license") = "Dual MIT/GPL";
