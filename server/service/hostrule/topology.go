package hostrule

import (
	"cmp"
	"net/netip"
	"slices"
	"strconv"
	"time"

	hostruleReq "hostrules/server/model/hostrule/request"
	hostruleRes "hostrules/server/model/hostrule/response"
)

const (
	maxTopologyHosts = 32
	maxTopologyPeers = 28
	maxTopologyLinks = 112
)

type observedAddress struct {
	projectGroup uint
	address      string
}

// GetTopology summarizes the recent connection records of the hosts that match the filter.
func (s *FlowService) GetTopology(info hostruleReq.TopologySearch) (hostruleRes.Topology, error) {
	hosts, err := allHosts()
	if err != nil {
		return hostruleRes.Topology{}, err
	}
	minutes := info.Minutes
	if minutes == 0 {
		minutes = 15
	}
	now := time.Now().UTC()
	return buildTopology(flows.recent(now.Add(-time.Duration(minutes)*time.Minute)), now, info.FlowFilter, hosts), nil
}

func buildTopology(recent []hostruleRes.FlowRecord, now time.Time, filter hostruleReq.FlowFilter, hosts []hostruleRes.HostResponse) hostruleRes.Topology {
	result := hostruleRes.Topology{GeneratedAt: now, Nodes: []hostruleRes.TopologyNode{}, Links: []hostruleRes.TopologyLink{}, Latest: []hostruleRes.FlowRecord{}}
	inventory := make(map[string]hostruleRes.HostResponse, len(hosts))
	nodes := make(map[string]hostruleRes.TopologyNode)
	for _, host := range hosts {
		if filter.ProjectGroupID != nil && host.ProjectGroupID != *filter.ProjectGroupID {
			continue
		}
		inventory[host.AgentID] = host
		if filter.AgentID == "" || filter.AgentID == host.AgentID {
			node := topologyHost(host, now)
			nodes[node.ID] = node
			result.Summary.Hosts++
			if node.Online {
				result.Summary.Online++
			}
		}
	}
	owners := make(map[observedAddress]string)
	for _, record := range recent {
		host, known := inventory[record.AgentID]
		if !known || host.ProjectGroupID != record.ProjectGroupID || !usableHostAddress(record.LocalAddress) {
			continue
		}
		key := observedAddress{record.ProjectGroupID, record.LocalAddress}
		if owner, exists := owners[key]; exists && owner != host.AgentID {
			owners[key] = "" // Shared or ambiguous IPs stay peer nodes.
		} else if !exists {
			owners[key] = host.AgentID
		}
	}

	type edge struct{ source, target string }
	links := make(map[edge]hostruleRes.TopologyLink)
	for _, record := range recent {
		host, known := inventory[record.AgentID]
		if !known || host.ProjectGroupID != record.ProjectGroupID ||
			(filter.AgentID != "" && filter.AgentID != host.AgentID) ||
			(filter.Direction != "" && filter.Direction != record.Direction) {
			continue
		}
		if len(result.Latest) < 8 {
			result.Latest = append(result.Latest, record)
		}
		local := nodes["host/"+host.AgentID]
		local.Records++
		if local.Address == "" && usableHostAddress(record.LocalAddress) {
			local.Address = record.LocalAddress
		}
		nodes[local.ID] = local
		remote := topologyPeer(record, host, now, owners, inventory, nodes)
		remote.Records++
		nodes[remote.ID] = remote
		key := edge{local.ID, remote.ID}
		if record.Direction == "inbound" {
			key.source, key.target = key.target, key.source
			result.Summary.Inbound++
		} else {
			result.Summary.Outbound++
		}
		link := links[key]
		link.Source, link.Target = key.source, key.target
		link.Records++
		if record.Outcome == "blocked" {
			link.Blocked++
			result.Summary.Blocked++
		}
		links[key] = link
	}

	hostNodes, peerNodes := make([]hostruleRes.TopologyNode, 0, len(inventory)), make([]hostruleRes.TopologyNode, 0)
	for _, node := range nodes {
		if node.Kind == "host" {
			hostNodes = append(hostNodes, node)
		} else {
			peerNodes = append(peerNodes, node)
		}
	}
	compareNodes := func(a, b hostruleRes.TopologyNode) int {
		return cmp.Or(cmp.Compare(b.Records, a.Records), cmp.Compare(a.ID, b.ID))
	}
	slices.SortFunc(hostNodes, compareNodes)
	slices.SortFunc(peerNodes, compareNodes)
	result.Truncated = len(hostNodes) > maxTopologyHosts || len(peerNodes) > maxTopologyPeers
	result.Nodes = append(result.Nodes, hostNodes[:min(len(hostNodes), maxTopologyHosts)]...)
	result.Nodes = append(result.Nodes, peerNodes[:min(len(peerNodes), maxTopologyPeers)]...)
	visible := make(map[string]bool, len(result.Nodes))
	for _, node := range result.Nodes {
		visible[node.ID] = true
	}
	for _, link := range links {
		if visible[link.Source] && visible[link.Target] {
			result.Links = append(result.Links, link)
		}
	}
	slices.SortFunc(result.Links, func(a, b hostruleRes.TopologyLink) int {
		return cmp.Or(cmp.Compare(b.Records, a.Records), cmp.Compare(a.Source, b.Source), cmp.Compare(a.Target, b.Target))
	})
	if len(result.Links) > maxTopologyLinks {
		result.Truncated = true
		result.Links = result.Links[:maxTopologyLinks]
	}
	return result
}

func topologyHost(host hostruleRes.HostResponse, now time.Time) hostruleRes.TopologyNode {
	label := host.Hostname
	if label == "" {
		label = host.AgentID
	}
	return hostruleRes.TopologyNode{ID: "host/" + host.AgentID, Label: label, Kind: "host", AgentID: host.AgentID, HostID: host.ID,
		TelemetryStatus: host.TelemetryStatus, AuditStatus: host.AuditStatus, Online: host.LastSeen != nil && now.Sub(*host.LastSeen) < 2*time.Minute}
}

func topologyPeer(record hostruleRes.FlowRecord, local hostruleRes.HostResponse, now time.Time, owners map[observedAddress]string,
	inventory map[string]hostruleRes.HostResponse, nodes map[string]hostruleRes.TopologyNode) hostruleRes.TopologyNode {
	if owner := owners[observedAddress{record.ProjectGroupID, record.RemoteAddress}]; owner != "" && owner != local.AgentID {
		if node, ok := nodes["host/"+owner]; ok {
			return node
		}
		node := topologyHost(inventory[owner], now)
		node.Address = record.RemoteAddress
		return node
	}
	ip, _ := netip.ParseAddr(record.RemoteAddress)
	id := "peer/" + strconv.FormatUint(uint64(record.ProjectGroupID), 10) + "/" + record.RemoteAddress
	kind := "external"
	if ip.IsLoopback() {
		id = "loopback/" + local.AgentID + "/" + record.RemoteAddress
		kind = "local"
	} else if ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsMulticast() {
		kind = "local"
	}
	if node, ok := nodes[id]; ok {
		return node
	}
	return hostruleRes.TopologyNode{ID: id, Label: record.RemoteAddress, Address: record.RemoteAddress, Kind: kind}
}

func usableHostAddress(address string) bool {
	ip, err := netip.ParseAddr(address)
	return err == nil && !ip.IsLoopback() && !ip.IsUnspecified() && !ip.IsMulticast() && !ip.IsLinkLocalUnicast()
}
