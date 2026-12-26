// SPDX-License-Identifier: MIT
// Stateful security group filter for TC clsact ingress and egress. It never changes packets.
typedef unsigned char u8;
typedef unsigned short u16;
typedef unsigned int u32;
typedef unsigned long long u64;

#define SEC(x) __attribute__((section(x), used))
#define INLINE static __inline __attribute__((always_inline))
#define MAP_INT(name, value) int (*name)[value]
#define MAP_TYPE(name, value) value *name
#define ARRAY 2
#define PERCPU_ARRAY 6
#define LRU_HASH 9
#define TC_ACT_OK 0
#define TC_ACT_SHOT 2
#define MAX_RULES 256
#define ALLOW 1
#define TCP_LISTEN 10

struct __sk_buff {
    u32 len, pkt_type, mark, queue_mapping, protocol, vlan_present, vlan_tci, vlan_proto;
    u32 priority, ingress_ifindex, ifindex, tc_index, cb[5], hash, tc_classid, data, data_end;
};

struct bpf_sock {
    u32 bound_dev_if, family, type, protocol, mark, priority, src_ip4, src_ip6[4];
    u32 src_port, dst_port, dst_ip4, dst_ip6[4], state;
};

struct sock_tuple {
    union {
        struct { u32 saddr, daddr; u16 sport, dport; } ipv4;
        struct { u32 saddr[4], daddr[4]; u16 sport, dport; } ipv6;
    };
};

// Addresses and masks keep network byte order; userspace masks addr before writing it.
struct rule {
    u32 addr[4];
    u32 mask[4];
    u16 port_from;
    u16 port_to;
    u8 protocol; // 0 all, 1 ICMP or ICMPv6, 6 TCP, 17 UDP
    u8 action;   // 1 allow, 2 deny
    u8 family;   // 4 or 6
    u8 pad;
};

struct slot {
    u32 count[2]; // ingress, egress
};

struct flow_key {
    u32 local[4];
    u32 remote[4];
    u16 local_port;
    u16 remote_port;
    u8 protocol;
    u8 family;
    u16 pad;
};

struct packet {
    struct flow_key key;
    u16 port; // destination port in host order, matched against rule port ranges
    u8 tcp_new;
};

struct {
    MAP_INT(type, ARRAY);
    MAP_INT(max_entries, 1);
    MAP_TYPE(key, u32);
    MAP_TYPE(value, u32);
} active SEC(".maps");

struct {
    MAP_INT(type, ARRAY);
    MAP_INT(max_entries, 2);
    MAP_TYPE(key, u32);
    MAP_TYPE(value, struct slot);
} slots SEC(".maps");

// Indexed by slot * 512 + direction * 256 + position, in evaluation order.
struct {
    MAP_INT(type, ARRAY);
    MAP_INT(max_entries, 2 * 2 * MAX_RULES);
    MAP_TYPE(key, u32);
    MAP_TYPE(value, struct rule);
} rules SEC(".maps");

struct {
    MAP_INT(type, LRU_HASH);
    MAP_INT(max_entries, 65536);
    MAP_TYPE(key, struct flow_key);
    MAP_TYPE(value, u64);
} flows SEC(".maps");

struct {
    MAP_INT(type, PERCPU_ARRAY);
    MAP_INT(max_entries, 2);
    MAP_TYPE(key, u32);
    MAP_TYPE(value, u64);
} drops SEC(".maps");

static void *(*map_lookup)(void *, const void *) = (void *)1;
static long (*map_update)(void *, const void *, const void *, u64) = (void *)2;
static u64 (*now_ns)(void) = (void *)5;
static long (*load_bytes)(const void *, u32, void *, u32) = (void *)26;
static struct bpf_sock *(*sk_lookup_tcp)(void *, struct sock_tuple *, u32, u64, u64) = (void *)84;
static long (*sk_release)(void *) = (void *)86;

INLINE u16 read16(const u8 *p) {
    return ((u16)p[0] << 8) | p[1];
}

INLINE u64 idle_timeout(u8 protocol) {
    if (protocol == 6)
        return 3600ULL * 1000000000ULL;
    if (protocol == 17)
        return 120ULL * 1000000000ULL;
    if (protocol == 1 || protocol == 58)
        return 30ULL * 1000000000ULL;
    return 600ULL * 1000000000ULL;
}

// Returns 1 for traffic that is never filtered: ICMP errors, IPv6 neighbor discovery and MLD.
INLINE int icmp_control(u8 family, u8 type) {
    if (family == 4)
        return type == 3 || type == 11 || type == 12;
    return (type >= 1 && type <= 4) || (type >= 130 && type <= 137) || type == 143;
}

// Parses the packet into a flow key seen from this host. Returns 0 to pass, 1 to filter.
INLINE int parse(struct __sk_buff *skb, int ingress, struct packet *pkt) {
    u16 ether = ((skb->protocol & 0xff) << 8) | (skb->protocol >> 8);
    u32 offset = 14;
    u8 head[40];
    #pragma unroll
    for (int tag = 0; tag < 2; tag++) {
        if (ether != 0x8100 && ether != 0x88a8)
            break;
        if (load_bytes(skb, offset + 2, head, 2))
            return 0;
        ether = read16(head);
        offset += 4;
    }

    u32 *src = ingress ? pkt->key.remote : pkt->key.local;
    u32 *dst = ingress ? pkt->key.local : pkt->key.remote;
    u8 protocol;
    if (ether == 0x0800) {
        if (load_bytes(skb, offset, head, 20) || (head[0] >> 4) != 4)
            return 0;
        u32 size = (head[0] & 15) * 4;
        if (size < 20)
            return 0;
        if (read16(head + 6) & 0x1fff)
            return 0; // Later fragments carry no ports; reassembly needs the checked first fragment.
        pkt->key.family = 4;
        __builtin_memcpy(src, head + 12, 4);
        __builtin_memcpy(dst, head + 16, 4);
        protocol = head[9];
        offset += size;
    } else if (ether == 0x86dd) {
        if (load_bytes(skb, offset, head, 40) || (head[0] >> 4) != 6)
            return 0;
        pkt->key.family = 6;
        __builtin_memcpy(src, head + 8, 16);
        __builtin_memcpy(dst, head + 24, 16);
        protocol = head[6];
        offset += 40;
        #pragma unroll
        for (int extension = 0; extension < 4; extension++) {
            if (protocol == 44) {
                if (load_bytes(skb, offset, head, 8))
                    return 0;
                if (read16(head + 2) & 0xfff8)
                    return 0;
                protocol = head[0];
                offset += 8;
            } else if (protocol == 0 || protocol == 43 || protocol == 60 || protocol == 51) {
                if (load_bytes(skb, offset, head, 2))
                    return 0;
                u32 size = protocol == 51 ? (head[1] + 2) * 4 : (head[1] + 1) * 8;
                protocol = head[0];
                offset += size;
            } else {
                break;
            }
        }
    } else {
        return 0;
    }

    pkt->key.protocol = protocol;
    if (protocol == 6 || protocol == 17) {
        if (load_bytes(skb, offset, head, protocol == 6 ? 14 : 4))
            return 1; // Truncated headers fall through to the rules without ports.
        u16 source = read16(head), destination = read16(head + 2);
        pkt->key.local_port = ingress ? destination : source;
        pkt->key.remote_port = ingress ? source : destination;
        pkt->port = destination;
        pkt->tcp_new = protocol == 6 && (head[13] & 0x12) == 0x02;
    } else if ((pkt->key.family == 4 && protocol == 1) || (pkt->key.family == 6 && protocol == 58)) {
        if (load_bytes(skb, offset, head, 8))
            return 1;
        if (icmp_control(pkt->key.family, head[0]))
            return 0;
        // Echo requests and replies share the identifier so replies match the request's flow.
        if (head[0] == 0 || head[0] == 8 || head[0] == 128 || head[0] == 129) {
            pkt->key.local_port = read16(head + 4);
            pkt->key.remote_port = pkt->key.local_port;
        }
    }
    return 1;
}

INLINE int matches(const struct rule *r, const struct packet *pkt) {
    if (r->family != pkt->key.family)
        return 0;
    u8 protocol = pkt->key.protocol;
    if (r->protocol == 1) {
        if (protocol != (pkt->key.family == 4 ? 1 : 58))
            return 0;
    } else if (r->protocol) {
        if (r->protocol != protocol || pkt->port < r->port_from || pkt->port > r->port_to)
            return 0;
    }
    return (pkt->key.remote[0] & r->mask[0]) == r->addr[0] && (pkt->key.remote[1] & r->mask[1]) == r->addr[1] &&
           (pkt->key.remote[2] & r->mask[2]) == r->addr[2] && (pkt->key.remote[3] & r->mask[3]) == r->addr[3];
}

// Rules arrive sorted by priority with deny first; the first match decides.
INLINE int allowed(u32 direction, const struct packet *pkt) {
    u32 zero = 0;
    u32 *current = map_lookup(&active, &zero);
    if (!current)
        return direction;
    u32 index = *current & 1;
    struct slot *slot = map_lookup(&slots, &index);
    if (!slot)
        return direction;
    u32 count = slot->count[direction & 1];
    u32 base = index * 2 * MAX_RULES + direction * MAX_RULES;
    for (u32 i = 0; i < MAX_RULES; i++) {
        if (i >= count)
            break;
        u32 key = base + i;
        struct rule *r = map_lookup(&rules, &key);
        if (!r)
            break;
        if (matches(r, pkt))
            return r->action == ALLOW;
    }
    return direction; // Ingress (0) denies, egress (1) allows.
}

// Keeps TCP connections that were established before the rules changed.
INLINE int established(struct __sk_buff *skb, const struct packet *pkt) {
    struct sock_tuple tuple = {};
    u32 size;
    if (pkt->key.family == 4) {
        tuple.ipv4.saddr = pkt->key.remote[0];
        tuple.ipv4.daddr = pkt->key.local[0];
        tuple.ipv4.sport = __builtin_bswap16(pkt->key.remote_port);
        tuple.ipv4.dport = __builtin_bswap16(pkt->key.local_port);
        size = sizeof(tuple.ipv4);
    } else {
        __builtin_memcpy(tuple.ipv6.saddr, pkt->key.remote, 16);
        __builtin_memcpy(tuple.ipv6.daddr, pkt->key.local, 16);
        tuple.ipv6.sport = __builtin_bswap16(pkt->key.remote_port);
        tuple.ipv6.dport = __builtin_bswap16(pkt->key.local_port);
        size = sizeof(tuple.ipv6);
    }
    struct bpf_sock *sk = sk_lookup_tcp(skb, &tuple, size, (u64)-1, 0);
    if (!sk)
        return 0;
    u32 state = sk->state;
    sk_release(sk);
    return state != TCP_LISTEN;
}

INLINE int filter(struct __sk_buff *skb, u32 direction) {
    struct packet pkt = {};
    if (!parse(skb, direction == 0, &pkt))
        return TC_ACT_OK;
    u64 now = now_ns();
    u64 *seen = map_lookup(&flows, &pkt.key);
    if (seen && now - *seen < idle_timeout(pkt.key.protocol)) {
        if (now - *seen > 1000000000ULL)
            *seen = now;
        return TC_ACT_OK;
    }
    if ((pkt.key.protocol == 6 && !pkt.tcp_new && established(skb, &pkt)) || allowed(direction, &pkt)) {
        map_update(&flows, &pkt.key, &now, 0);
        return TC_ACT_OK;
    }
    u64 *count = map_lookup(&drops, &direction);
    if (count)
        *count += 1;
    return TC_ACT_SHOT;
}

SEC("tc")
int hostrule_ingress(struct __sk_buff *skb) {
    return filter(skb, 0);
}

SEC("tc")
int hostrule_egress(struct __sk_buff *skb) {
    return filter(skb, 1);
}

char _license[] SEC("license") = "Dual MIT/GPL";
