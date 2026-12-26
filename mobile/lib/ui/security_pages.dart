import 'package:flutter/material.dart';

import '../api/models.dart';
import '../session.dart';
import 'rule_editor.dart';
import 'widgets.dart';

class SecurityGroupsPage extends StatefulWidget {
  const SecurityGroupsPage({super.key, required this.session});

  final Session session;

  @override
  State<SecurityGroupsPage> createState() => _SecurityGroupsPageState();
}

class _SecurityGroupsPageState extends State<SecurityGroupsPage> {
  List<SecurityGroup> groups = [];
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
      final data = await widget.session.guard((api) => api.get('/api/securityGroup/getSecurityGroupList', query: {'pageSize': 2048}));
      if (!mounted) return;
      setState(() {
        groups = PageResult.fromJson(data, SecurityGroup.fromJson).list;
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

  Future<void> createGroup() async {
    final name = TextEditingController();
    final description = TextEditingController();
    final ok = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('创建安全组'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            TextField(controller: name, decoration: const InputDecoration(labelText: '名称')),
            TextField(controller: description, decoration: const InputDecoration(labelText: '描述')),
          ],
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context, false), child: const Text('取消')),
          FilledButton(onPressed: () => Navigator.pop(context, true), child: const Text('创建')),
        ],
      ),
    );
    if (ok != true) return;
    try {
      await widget.session.guard((api) => api.post('/api/securityGroup/createSecurityGroup', body: {
            'name': name.text.trim(),
            'description': description.text.trim(),
          }));
      await refresh();
    } catch (err) {
      if (mounted) showMessage(context, err);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: const Text('安全组'),
        actions: [
          IconButton(onPressed: refresh, icon: const Icon(Icons.refresh)),
          IconButton(onPressed: createGroup, icon: const Icon(Icons.add)),
        ],
      ),
      body: loading
          ? const Center(child: CircularProgressIndicator())
          : error != null
              ? EmptyHint(error!)
              : groups.isEmpty
                  ? const EmptyHint('还没有安全组')
                  : ListView.separated(
                      itemCount: groups.length,
                      separatorBuilder: (_, _) => const Divider(height: 1),
                      itemBuilder: (context, index) {
                        final group = groups[index];
                        return ListTile(
                          title: Text(group.name),
                          subtitle: Text('入方向 ${group.ingressRules} · 出方向 ${group.egressRules} · 主机 ${group.hosts}'),
                          trailing: group.isDefault ? const StatusChip('默认') : null,
                          onTap: () async {
                            await Navigator.push(context, MaterialPageRoute(
                              builder: (_) => SecurityGroupDetailPage(session: widget.session, groupId: group.id),
                            ));
                            refresh();
                          },
                        );
                      },
                    ),
    );
  }
}

class SecurityGroupDetailPage extends StatefulWidget {
  const SecurityGroupDetailPage({super.key, required this.session, required this.groupId});

  final Session session;
  final int groupId;

  @override
  State<SecurityGroupDetailPage> createState() => _SecurityGroupDetailPageState();
}

class _SecurityGroupDetailPageState extends State<SecurityGroupDetailPage> {
  SecurityGroup? group;
  List<Rule> rules = [];
  String direction = 'ingress';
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
      await widget.session.guard((api) async {
        final groupData = await api.get('/api/securityGroup/findSecurityGroup', query: {'ID': widget.groupId});
        final ruleData = await api.get('/api/securityRule/getSecurityRuleList', query: {
          'securityGroupId': widget.groupId,
          'pageSize': 200,
        });
        if (!mounted) return;
        setState(() {
          group = SecurityGroup.fromJson(Map<String, dynamic>.from(groupData as Map));
          rules = PageResult.fromJson(ruleData, Rule.fromJson).list;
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

  Future<void> saveRule({Rule? existing}) async {
    final edited = await editRule(context, initial: existing, direction: direction);
    if (edited == null) return;
    try {
      await widget.session.guard((api) async {
        final body = edited.toInput(groupId: widget.groupId);
        if (existing == null) {
          await api.post('/api/securityRule/createSecurityRule', body: body);
        } else {
          await api.put('/api/securityRule/updateSecurityRule', body: {...body, 'ID': existing.id});
        }
      });
      await refresh();
    } catch (err) {
      if (mounted) showMessage(context, err);
    }
  }

  Future<void> deleteRule(Rule rule) async {
    if (!await confirm(context, '删除规则', '删除后立即下发到引用该安全组的主机。')) return;
    try {
      await widget.session.guard((api) => api.delete('/api/securityRule/deleteSecurityRule', body: {'ID': rule.id}));
      await refresh();
    } catch (err) {
      if (mounted) showMessage(context, err);
    }
  }

  Future<void> deleteGroup() async {
    final current = group;
    if (current == null || current.isDefault) return;
    if (!await confirm(context, '删除安全组', '请先移出关联主机。')) return;
    try {
      await widget.session.guard((api) => api.delete('/api/securityGroup/deleteSecurityGroup', body: {'ID': current.id}));
      if (mounted) Navigator.pop(context);
    } catch (err) {
      if (mounted) showMessage(context, err);
    }
  }

  @override
  Widget build(BuildContext context) {
    final rows = rules.where((rule) => rule.direction == direction).toList();
    return Scaffold(
      appBar: AppBar(
        title: Text(group?.name ?? '安全组'),
        actions: [
          IconButton(onPressed: refresh, icon: const Icon(Icons.refresh)),
          if (group != null && !group!.isDefault) IconButton(onPressed: deleteGroup, icon: const Icon(Icons.delete_outline)),
        ],
      ),
      body: loading
          ? const Center(child: CircularProgressIndicator())
          : error != null
              ? EmptyHint(error!)
              : Column(
                  children: [
                    Padding(
                      padding: const EdgeInsets.all(12),
                      child: SegmentedButton<String>(
                        segments: const [
                          ButtonSegment(value: 'ingress', label: Text('入方向')),
                          ButtonSegment(value: 'egress', label: Text('出方向')),
                        ],
                        selected: {direction},
                        onSelectionChanged: (value) => setState(() => direction = value.first),
                      ),
                    ),
                    Align(
                      alignment: Alignment.centerRight,
                      child: TextButton.icon(onPressed: () => saveRule(), icon: const Icon(Icons.add), label: const Text('添加规则')),
                    ),
                    Expanded(
                      child: rows.isEmpty
                          ? const EmptyHint('这个方向还没有规则')
                          : ListView(children: rows.map((rule) => RuleTile(
                                rule: rule,
                                onEdit: () => saveRule(existing: rule),
                                onDelete: () => deleteRule(rule),
                              )).toList()),
                    ),
                  ],
                ),
    );
  }
}
