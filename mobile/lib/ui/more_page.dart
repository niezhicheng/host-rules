import 'package:flutter/material.dart';

import '../api/models.dart';
import '../session.dart';
import 'widgets.dart';

class MorePage extends StatelessWidget {
  const MorePage({super.key, required this.session});

  final Session session;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('更多')),
      body: ListView(
        children: [
          ListTile(
            leading: const Icon(Icons.hub_outlined),
            title: const Text('网络拓扑'),
            onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => TopologyPage(session: session))),
          ),
          ListTile(
            leading: const Icon(Icons.folder_outlined),
            title: const Text('项目组'),
            onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => GroupsPage(session: session))),
          ),
          ListTile(
            leading: const Icon(Icons.storage_outlined),
            title: const Text('系统设置'),
            onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => SettingsPage(session: session))),
          ),
          ListTile(
            leading: const Icon(Icons.logout),
            title: const Text('退出登录'),
            onTap: session.logout,
          ),
        ],
      ),
    );
  }
}

class TopologyPage extends StatefulWidget {
  const TopologyPage({super.key, required this.session});

  final Session session;

  @override
  State<TopologyPage> createState() => _TopologyPageState();
}

class _TopologyPageState extends State<TopologyPage> {
  Topology? topology;
  String? error;

  @override
  void initState() {
    super.initState();
    refresh();
  }

  Future<void> refresh() async {
    try {
      final data = await widget.session.guard((api) => api.get('/api/flow/getTopology', query: {'minutes': 15}));
      if (!mounted) return;
      setState(() {
        topology = Topology.fromJson(data);
        error = null;
      });
    } catch (err) {
      if (mounted) setState(() => error = err.toString());
    }
  }

  @override
  Widget build(BuildContext context) {
    final data = topology;
    return Scaffold(
      appBar: AppBar(title: const Text('网络拓扑'), actions: [IconButton(onPressed: refresh, icon: const Icon(Icons.refresh))]),
      body: error != null
          ? EmptyHint(error!)
          : data == null
              ? const Center(child: CircularProgressIndicator())
              : ListView(
                  padding: const EdgeInsets.all(16),
                  children: [
                    Text('主机 ${data.hosts} · 在线 ${data.online}'),
                    Text('入方向记录 ${data.inbound} · 出方向记录 ${data.outbound}'),
                    const SizedBox(height: 12),
                    const Text('节点', style: TextStyle(fontWeight: FontWeight.w600)),
                    ...data.nodes.map((node) => ListTile(
                          contentPadding: EdgeInsets.zero,
                          title: Text(asString(node['label'])),
                          subtitle: Text('${asString(node['kind'])} · 记录 ${asInt(node['records'])}'),
                          trailing: StatusChip(node['online'] == true ? '在线' : '离线', tone: node['online'] == true ? ChipTone.good : ChipTone.neutral),
                        )),
                    const Text('连接关系', style: TextStyle(fontWeight: FontWeight.w600)),
                    ...data.links.map((link) => ListTile(
                          contentPadding: EdgeInsets.zero,
                          title: Text('${asString(link['source'])} → ${asString(link['target'])}'),
                          subtitle: Text('记录 ${asInt(link['records'])}'),
                        )),
                  ],
                ),
    );
  }
}

class GroupsPage extends StatefulWidget {
  const GroupsPage({super.key, required this.session});

  final Session session;

  @override
  State<GroupsPage> createState() => _GroupsPageState();
}

class _GroupsPageState extends State<GroupsPage> {
  List<ProjectGroup> groups = [];
  String? error;

  @override
  void initState() {
    super.initState();
    refresh();
  }

  Future<void> refresh() async {
    try {
      final data = await widget.session.guard((api) => api.get('/api/projectGroup/getProjectGroupList', query: {'pageSize': 2048}));
      if (!mounted) return;
      setState(() {
        groups = PageResult.fromJson(data, ProjectGroup.fromJson).list;
        error = null;
      });
    } catch (err) {
      if (mounted) setState(() => error = err.toString());
    }
  }

  Future<void> edit({ProjectGroup? group}) async {
    final name = TextEditingController(text: group?.name ?? '');
    final ok = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(group == null ? '创建项目组' : '重命名项目组'),
        content: TextField(controller: name, decoration: const InputDecoration(labelText: '名称')),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context, false), child: const Text('取消')),
          FilledButton(onPressed: () => Navigator.pop(context, true), child: const Text('保存')),
        ],
      ),
    );
    if (ok != true) return;
    try {
      await widget.session.guard((api) async {
        if (group == null) {
          await api.post('/api/projectGroup/createProjectGroup', body: {'name': name.text.trim()});
        } else {
          await api.put('/api/projectGroup/updateProjectGroup', body: {'ID': group.id, 'name': name.text.trim()});
        }
      });
      await refresh();
    } catch (err) {
      if (mounted) showMessage(context, err);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: const Text('项目组'),
        actions: [IconButton(onPressed: () => edit(), icon: const Icon(Icons.add))],
      ),
      body: error != null
          ? EmptyHint(error!)
          : ListView(
              children: [
                const ListTile(title: Text('默认分组'), subtitle: Text('未指定项目组的主机显示在这里，不能重命名或删除')),
                ...groups.map((group) => ListTile(
                      title: Text(group.name),
                      trailing: Wrap(children: [
                        IconButton(onPressed: () => edit(group: group), icon: const Icon(Icons.edit_outlined)),
                        IconButton(
                          icon: const Icon(Icons.delete_outline),
                          onPressed: () async {
                            if (!await confirm(context, '删除项目组', '组内主机需要先移出。')) return;
                            try {
                              await widget.session.guard((api) => api.delete('/api/projectGroup/deleteProjectGroup', body: {'ID': group.id}));
                              await refresh();
                            } catch (err) {
                              if (context.mounted) showMessage(context, err);
                            }
                          },
                        ),
                      ]),
                    )),
              ],
            ),
    );
  }
}

class SettingsPage extends StatefulWidget {
  const SettingsPage({super.key, required this.session});

  final Session session;

  @override
  State<SettingsPage> createState() => _SettingsPageState();
}

class _SettingsPageState extends State<SettingsPage> {
  DatabaseSettings? settings;
  String? error;

  @override
  void initState() {
    super.initState();
    refresh();
  }

  Future<void> refresh() async {
    try {
      final data = await widget.session.guard((api) => api.get('/api/system/getDatabase'));
      if (!mounted) return;
      setState(() {
        settings = DatabaseSettings.fromJson(data);
        error = null;
      });
    } catch (err) {
      if (mounted) setState(() => error = err.toString());
    }
  }

  @override
  Widget build(BuildContext context) {
    final current = settings;
    return Scaffold(
      appBar: AppBar(title: const Text('系统设置')),
      body: error != null
          ? EmptyHint(error!)
          : current == null
              ? const Center(child: CircularProgressIndicator())
              : ListView(
                  padding: const EdgeInsets.all(16),
                  children: [
                    Text('控制面 ${widget.session.baseUrl}'),
                    const SizedBox(height: 12),
                    Text('当前数据库 ${current.dbType}'),
                    Text(current.summary.isEmpty ? '未返回连接摘要' : current.summary),
                    const SizedBox(height: 12),
                    const Text('切换数据库请在网页控制台的系统设置中操作。手机会在切换并重启后重新登录。'),
                  ],
                ),
    );
  }
}
