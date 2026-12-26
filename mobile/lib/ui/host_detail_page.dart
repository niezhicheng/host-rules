import 'package:flutter/material.dart';

import '../api/models.dart';
import '../audit.dart';
import '../session.dart';
import 'rule_editor.dart';
import 'widgets.dart';

class HostDetailPage extends StatefulWidget {
  const HostDetailPage({super.key, required this.session, required this.hostId});

  final Session session;
  final int hostId;

  @override
  State<HostDetailPage> createState() => _HostDetailPageState();
}

class _HostDetailPageState extends State<HostDetailPage> with SingleTickerProviderStateMixin {
  late final TabController tabs;
  Host? host;
  List<ProjectGroup> groups = [];
  List<SecurityGroup> securityGroups = [];
  List<Rule> hostRules = [];
  EffectiveRules? effective;
  Protection? protection;
  List<AuditEvent> events = [];
  List<HostFlow> flows = [];
  String auditFilter = 'all';
  bool loading = true;
  String? error;

  @override
  void initState() {
    super.initState();
    tabs = TabController(length: 6, vsync: this);
    refresh();
  }

  @override
  void dispose() {
    tabs.dispose();
    super.dispose();
  }

  Future<void> refresh() async {
    setState(() {
      loading = true;
      error = null;
    });
    try {
      await widget.session.guard((api) async {
        final current = Host.fromJson(Map<String, dynamic>.from(await api.get('/api/host/findHost', query: {'ID': widget.hostId}) as Map));
        final groupData = await api.get('/api/projectGroup/getProjectGroupList', query: {'pageSize': 2048});
        final sgData = await api.get('/api/securityGroup/getSecurityGroupList', query: {'pageSize': 2048});
        final ruleData = await api.get('/api/hostRule/getHostRuleList', query: {'hostId': widget.hostId, 'pageSize': 200});
        final effectiveData = await api.get('/api/securityRule/getEffectiveRules', query: {'hostId': widget.hostId});
        final protectionData = await api.get('/api/protection/findProtection', query: {'hostId': widget.hostId});
        final auditEvents = await _loadAudit(api, current.agentId);
        final flowData = await api.get('/api/flow/getFlowList', query: {'agentId': current.agentId, 'after': 0, 'wait': false});
        if (!mounted) return;
        final protectionMap = protectionData is Map ? Map<String, dynamic>.from(protectionData) : <String, dynamic>{};
        final flowMap = flowData is Map ? Map<String, dynamic>.from(flowData) : <String, dynamic>{};
        setState(() {
          host = current;
          groups = PageResult.fromJson(groupData, ProjectGroup.fromJson).list;
          securityGroups = PageResult.fromJson(sgData, SecurityGroup.fromJson).list;
          hostRules = PageResult.fromJson(ruleData, Rule.fromJson).list;
          effective = EffectiveRules.fromJson(effectiveData);
          protection = Protection.fromJson(protectionMap['config']);
          events = auditEvents;
          flows = _list(flowMap['list'], HostFlow.fromJson).reversed.toList();
          loading = false;
        });
      });
    } catch (err) {
      if (!mounted) return;
      setState(() {
        loading = false;
        error = err.toString();
      });
    }
  }

  List<T> _list<T>(dynamic raw, T Function(Map<String, dynamic>) parse) {
    if (raw is! List) return [];
    return raw.whereType<Map>().map((item) => parse(Map<String, dynamic>.from(item))).toList();
  }

  Future<List<AuditEvent>> _loadAudit(dynamic api, String agentId) async {
    var cursor = 0;
    final collected = <AuditEvent>[];
    for (var pageIndex = 0; pageIndex < 8; pageIndex++) {
      final data = await api.get('/api/audit/getAuditEventList', query: {'agentId': agentId, 'after': cursor});
      final map = data is Map ? Map<String, dynamic>.from(data) : <String, dynamic>{};
      if (map['reset'] == true) {
        collected.clear();
        cursor = 0;
      }
      final previous = cursor;
      cursor = asInt(map['cursor']);
      final page = _list(map['list'], AuditEvent.fromJson);
      if (page.isNotEmpty) collected.insertAll(0, page.reversed);
      if (page.isEmpty || cursor == previous) break;
    }
    if (collected.length > 800) return collected.take(800).toList();
    return collected;
  }

  Future<void> saveRule(String direction, {Rule? existing}) async {
    final edited = await editRule(context, initial: existing, direction: direction);
    if (edited == null) return;
    try {
      await widget.session.guard((api) async {
        final body = edited.toInput(host: widget.hostId);
        if (existing == null) {
          await api.post('/api/hostRule/createHostRule', body: body);
        } else {
          await api.put('/api/hostRule/updateHostRule', body: {...body, 'ID': existing.id});
        }
      });
      await refresh();
    } catch (err) {
      if (mounted) showMessage(context, err);
    }
  }

  Future<void> deleteRule(Rule rule) async {
    if (!await confirm(context, '删除主机规则', '删除后立即生效。')) return;
    try {
      await widget.session.guard((api) => api.delete('/api/hostRule/deleteHostRule', body: {'ID': rule.id}));
      await refresh();
    } catch (err) {
      if (mounted) showMessage(context, err);
    }
  }

  @override
  Widget build(BuildContext context) {
    final current = host;
    return Scaffold(
      appBar: AppBar(
        title: Text(current?.hostname.isNotEmpty == true ? current!.hostname : (current?.agentId ?? '主机详情')),
        actions: [IconButton(onPressed: refresh, icon: const Icon(Icons.refresh))],
        bottom: TabBar(
          controller: tabs,
          isScrollable: true,
          tabs: const [
            Tab(text: '概况'),
            Tab(text: '入方向'),
            Tab(text: '出方向'),
            Tab(text: '防护'),
            Tab(text: '审计'),
            Tab(text: '连接'),
          ],
        ),
      ),
      body: loading
          ? const Center(child: CircularProgressIndicator())
          : error != null
              ? EmptyHint(error!)
              : current == null
                  ? const EmptyHint('主机不存在')
                  : TabBarView(
                      controller: tabs,
                      children: [
                        _overview(current),
                        _rules('ingress'),
                        _rules('egress'),
                        _protection(current),
                        _audit(current),
                        _flows(),
                      ],
                    ),
    );
  }

  Widget _overview(Host current) {
    final selected = current.securityGroupIds.toSet();
    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        Text(current.agentId, style: Theme.of(context).textTheme.titleMedium),
        const SizedBox(height: 8),
        Text('状态 ${current.onlineLabel} · ${platformLabel(current.platform)} · 连接采集 ${captureLabel(current.telemetryStatus)}'),
        Text('安全审计 ${auditStatusLabel(current.auditStatus)}'),
        const SizedBox(height: 12),
        DropdownButtonFormField<int>(
          initialValue: current.projectGroupId,
          decoration: const InputDecoration(labelText: '项目组', border: OutlineInputBorder()),
          items: [
            const DropdownMenuItem(value: 0, child: Text('默认分组')),
            ...groups.map((group) => DropdownMenuItem(value: group.id, child: Text(group.name))),
          ],
          onChanged: (value) async {
            if (value == null) return;
            try {
              await widget.session.guard((api) => api.put('/api/host/moveHost', body: {'ID': current.id, 'projectGroupId': value}));
              await refresh();
            } catch (err) {
              if (mounted) showMessage(context, err);
            }
          },
        ),
        const SizedBox(height: 16),
        const Text('引用安全组', style: TextStyle(fontWeight: FontWeight.w600)),
        const Text('最多 5 个。主机规则先于安全组规则匹配。'),
        ...securityGroups.map((group) => CheckboxListTile(
              value: selected.contains(group.id),
              title: Text(group.name),
              subtitle: Text(group.description.isEmpty ? '入方向 ${group.ingressRules} · 出方向 ${group.egressRules}' : group.description),
              onChanged: (checked) async {
                final next = {...selected};
                if (checked == true) {
                  if (next.length >= 5) {
                    showMessage(context, '一台主机最多引用 5 个安全组');
                    return;
                  }
                  next.add(group.id);
                } else {
                  next.remove(group.id);
                }
                try {
                  await widget.session.guard((api) => api.put('/api/host/setHostSecurityGroups', body: {
                        'ID': current.id,
                        'securityGroupIds': next.toList(),
                      }));
                  await refresh();
                } catch (err) {
                  if (mounted) showMessage(context, err);
                }
              },
            )),
        const SizedBox(height: 8),
        Text(effective?.filtering == true ? '当前已开始过滤，策略版本 ${effective?.revision ?? 0}' : '尚未引用安全组且没有主机规则时不过滤流量'),
        ...?effective?.rules.map((rule) => RuleTile(
              rule: rule,
              subtitle: rule.source == 'host' ? '主机规则' : '安全组 ${rule.securityGroupName}',
            )),
      ],
    );
  }

  Widget _rules(String direction) {
    final rows = hostRules.where((rule) => rule.direction == direction).toList();
    return Column(
      children: [
        Align(
          alignment: Alignment.centerRight,
          child: TextButton.icon(
            onPressed: () => saveRule(direction),
            icon: const Icon(Icons.add),
            label: const Text('添加主机规则'),
          ),
        ),
        Expanded(
          child: rows.isEmpty
              ? const EmptyHint('这个方向还没有主机规则')
              : ListView(children: rows.map((rule) => RuleTile(
                    rule: rule,
                    onEdit: () => saveRule(direction, existing: rule),
                    onDelete: () => deleteRule(rule),
                  )).toList()),
        ),
      ],
    );
  }

  Widget _protection(Host current) {
    final config = protection;
    if (current.platform != 'linux') return const EmptyHint('抗攻击防护仅支持 Linux');
    if (config == null) return const EmptyHint('尚未读取防护配置');
    Widget numberField(String label, int value, void Function(int) onChanged) {
      return Padding(
        padding: const EdgeInsets.only(bottom: 12),
        child: TextFormField(
          initialValue: '$value',
          keyboardType: TextInputType.number,
          decoration: InputDecoration(labelText: label, border: const OutlineInputBorder()),
          onChanged: (text) => onChanged(int.tryParse(text) ?? 0),
        ),
      );
    }

    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        SwitchListTile(
          contentPadding: EdgeInsets.zero,
          title: const Text('启用抗攻击防护'),
          value: config.enabled,
          onChanged: (value) => setState(() => config.enabled = value),
        ),
        numberField('单来源 SYN / 秒', config.synSource, (value) => config.synSource = value),
        numberField('网卡 SYN / 秒', config.synTotal, (value) => config.synTotal = value),
        numberField('单来源 UDP / 秒', config.udpSource, (value) => config.udpSource = value),
        numberField('网卡 UDP / 秒', config.udpTotal, (value) => config.udpTotal = value),
        numberField('单来源 ICMP / 秒', config.icmpSource, (value) => config.icmpSource = value),
        numberField('网卡 ICMP / 秒', config.icmpTotal, (value) => config.icmpTotal = value),
        numberField('扫描目标数 / 秒', config.scanTargets, (value) => config.scanTargets = value),
        FilledButton(
          onPressed: () async {
            if (config.enabled && !await confirm(context, '启用防护', '启用后会立即下发到这台 Linux 主机。')) return;
            try {
              await widget.session.guard((api) => api.put('/api/protection/saveProtection', body: config.toJson(current.id)));
              if (mounted) showMessage(context, '防护配置已保存');
              await refresh();
            } catch (err) {
              if (mounted) showMessage(context, err);
            }
          },
          child: const Text('保存防护'),
        ),
      ],
    );
  }

  Widget _audit(Host current) {
    if (current.platform != 'linux') return const EmptyHint('安全审计事件由 Linux auditd 上报');
    if (current.auditStatus == 'missing') return const EmptyHint('请安装auditd');
    final visible = auditFilter == 'all' ? events : events.where((event) => auditCategoryOf(event.type) == auditFilter).toList();
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.all(12),
          child: Text('状态 ${auditStatusLabel(current.auditStatus)} · 开关 ${auditEnabledLabel(current.audit.enabled)} · 丢失 ${current.audit.lost} · 规则 ${current.audit.rules.length}'),
        ),
        SizedBox(
          height: 42,
          child: ListView(
            scrollDirection: Axis.horizontal,
            padding: const EdgeInsets.symmetric(horizontal: 12),
            children: [
              Padding(
                padding: const EdgeInsets.only(right: 8),
                child: ChoiceChip(label: Text('全部 ${events.length}'), selected: auditFilter == 'all', onSelected: (_) => setState(() => auditFilter = 'all')),
              ),
              ...auditCategories.map((item) {
                final count = events.where((event) => auditCategoryOf(event.type) == item.id).length;
                return Padding(
                  padding: const EdgeInsets.only(right: 8),
                  child: ChoiceChip(
                    label: Text('${item.name} $count'),
                    selected: auditFilter == item.id,
                    onSelected: (_) => setState(() => auditFilter = item.id),
                  ),
                );
              }),
            ],
          ),
        ),
        Expanded(
          child: visible.isEmpty
              ? const EmptyHint('这一类最近没有事件')
              : ListView.builder(
                  itemCount: visible.length,
                  itemBuilder: (context, index) {
                    final event = visible[index];
                    return ListTile(
                      title: Text('${auditCategoryName(event.type)} · ${event.type}'),
                      subtitle: Text('${formatTime(event.time)}  ${event.result}  ${event.account}  ${event.summary}'),
                    );
                  },
                ),
        ),
      ],
    );
  }

  Widget _flows() {
    if (flows.isEmpty) return const EmptyHint('还没有连接记录');
    return ListView.builder(
      itemCount: flows.length,
      itemBuilder: (context, index) {
        final flow = flows[index];
        return ListTile(
          title: Text('${flow.direction == 'inbound' ? '入方向' : '出方向'} ${flow.protocol}'),
          subtitle: Text('${flow.localAddress}:${flow.localPort} → ${flow.remoteAddress}:${flow.remotePort}\n${formatTime(flow.time)}'),
          isThreeLine: true,
        );
      },
    );
  }
}
