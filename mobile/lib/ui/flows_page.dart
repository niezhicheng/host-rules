import 'package:flutter/material.dart';

import '../api/models.dart';
import '../session.dart';
import 'widgets.dart';

class FlowsPage extends StatefulWidget {
  const FlowsPage({super.key, required this.session});

  final Session session;

  @override
  State<FlowsPage> createState() => _FlowsPageState();
}

class _FlowsPageState extends State<FlowsPage> {
  List<HostFlow> flows = [];
  String? direction;
  bool loading = true;
  String? error;

  @override
  void initState() {
    super.initState();
    refresh();
  }

  Future<void> refresh() async {
    setState(() {
      loading = true;
      error = null;
    });
    try {
      final data = await widget.session.guard((api) => api.get('/api/flow/getFlowList', query: {
            'after': 0,
            'wait': false,
            if (direction != null) 'direction': direction,
          }));
      final map = data is Map ? Map<String, dynamic>.from(data) : <String, dynamic>{};
      final raw = map['list'];
      if (!mounted) return;
      setState(() {
        flows = raw is List
            ? raw.whereType<Map>().map((item) => HostFlow.fromJson(Map<String, dynamic>.from(item))).toList().reversed.toList()
            : [];
        loading = false;
      });
    } catch (err) {
      if (!mounted) return;
      setState(() {
        loading = false;
        error = err.toString();
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: const Text('连接记录'),
        actions: [IconButton(onPressed: refresh, icon: const Icon(Icons.refresh))],
      ),
      body: Column(
        children: [
          Padding(
            padding: const EdgeInsets.all(12),
            child: SegmentedButton<String>(
              segments: const [
                ButtonSegment(value: '', label: Text('全部')),
                ButtonSegment(value: 'inbound', label: Text('入方向')),
                ButtonSegment(value: 'outbound', label: Text('出方向')),
              ],
              selected: {direction ?? ''},
              onSelectionChanged: (value) {
                setState(() => direction = value.first.isEmpty ? null : value.first);
                refresh();
              },
            ),
          ),
          Expanded(
            child: loading
                ? const Center(child: CircularProgressIndicator())
                : error != null
                    ? EmptyHint(error!)
                    : flows.isEmpty
                        ? const EmptyHint('还没有连接记录')
                        : RefreshIndicator(
                            onRefresh: refresh,
                            child: ListView.builder(
                              padding: const EdgeInsets.only(bottom: 16),
                              itemCount: flows.length,
                              itemBuilder: (context, index) {
                                final flow = flows[index];
                                return ListTile(
                                  title: Text('${flow.agentId} · ${flow.protocol}'),
                                  subtitle: Text('${flow.localAddress}:${flow.localPort} → ${flow.remoteAddress}:${flow.remotePort}\n${formatTime(flow.time)}'),
                                  isThreeLine: true,
                                  trailing: Text(flow.direction == 'inbound' ? '入' : '出'),
                                );
                              },
                            ),
                          ),
          ),
        ],
      ),
    );
  }
}
