import 'package:flutter/material.dart';

import '../api/client.dart';
import '../api/models.dart';
import '../audit.dart';
import '../session.dart';
import 'host_detail_page.dart';
import 'widgets.dart';

class HostsPage extends StatefulWidget {
  const HostsPage({super.key, required this.session});

  final Session session;

  @override
  State<HostsPage> createState() => _HostsPageState();
}

class _HostsPageState extends State<HostsPage> {
  List<Host> hosts = [];
  List<ProjectGroup> groups = [];
  int? groupFilter;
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
      final result = await widget.session.guard((api) async {
        final hostData = await api.get('/api/host/getHostList', query: {
          'pageSize': 2048,
          if (groupFilter != null) 'projectGroupId': groupFilter,
        });
        final groupData = await api.get('/api/projectGroup/getProjectGroupList', query: {'pageSize': 2048});
        return (
          PageResult.fromJson(hostData, Host.fromJson).list,
          PageResult.fromJson(groupData, ProjectGroup.fromJson).list,
        );
      });
      if (!mounted) return;
      setState(() {
        hosts = result.$1;
        groups = result.$2;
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

  String groupName(int id) {
    if (id == 0) return '默认分组';
    for (final group in groups) {
      if (group.id == id) return group.name;
    }
    return '默认分组';
  }

  Future<void> addHost() async {
    final created = await showModalBottomSheet<bool>(
      context: context,
      isScrollControlled: true,
      builder: (context) => _EnrollSheet(session: widget.session, groups: groups),
    );
    if (created == true) refresh();
  }

  @override
  Widget build(BuildContext context) {
    final online = hosts.where((host) => host.online).length;
    return Scaffold(
      appBar: AppBar(
        title: const Text('主机'),
        actions: [
          IconButton(onPressed: refresh, icon: const Icon(Icons.refresh)),
          IconButton(onPressed: addHost, icon: const Icon(Icons.add)),
        ],
      ),
      body: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
            child: Row(
              children: [
                Expanded(child: Text('共 ${hosts.length} 台，在线 $online 台')),
                DropdownButton<int?>(
                  value: groupFilter,
                  hint: const Text('全部项目组'),
                  items: [
                    const DropdownMenuItem(value: null, child: Text('全部项目组')),
                    const DropdownMenuItem(value: 0, child: Text('默认分组')),
                    ...groups.map((group) => DropdownMenuItem(value: group.id, child: Text(group.name))),
                  ],
                  onChanged: (value) {
                    setState(() => groupFilter = value);
                    refresh();
                  },
                ),
              ],
            ),
          ),
          Expanded(
            child: loading
                ? const Center(child: CircularProgressIndicator())
                : error != null
                    ? EmptyHint(error!)
                    : hosts.isEmpty
                        ? const EmptyHint('当前没有主机')
                        : RefreshIndicator(
                            onRefresh: refresh,
                            child: ListView.separated(
                              itemCount: hosts.length,
                              separatorBuilder: (_, _) => const Divider(height: 1),
                              itemBuilder: (context, index) {
                                final host = hosts[index];
                                return ListTile(
                                  title: Text(host.hostname.isEmpty ? host.agentId : host.hostname),
                                  subtitle: Text('${host.agentId} · ${groupName(host.projectGroupId)} · ${platformLabel(host.platform)}'),
                                  trailing: Column(
                                    mainAxisAlignment: MainAxisAlignment.center,
                                    crossAxisAlignment: CrossAxisAlignment.end,
                                    children: [
                                      StatusChip(host.onlineLabel, tone: host.online ? ChipTone.good : ChipTone.neutral),
                                      const SizedBox(height: 4),
                                      Text(auditStatusLabel(host.auditStatus), style: const TextStyle(fontSize: 12)),
                                    ],
                                  ),
                                  onTap: () async {
                                    await Navigator.push(context, MaterialPageRoute(
                                      builder: (_) => HostDetailPage(session: widget.session, hostId: host.id),
                                    ));
                                    refresh();
                                  },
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

class _EnrollSheet extends StatefulWidget {
  const _EnrollSheet({required this.session, required this.groups});

  final Session session;
  final List<ProjectGroup> groups;

  @override
  State<_EnrollSheet> createState() => _EnrollSheetState();
}

class _EnrollSheetState extends State<_EnrollSheet> {
  final agentId = TextEditingController();
  final host = TextEditingController();
  final port = TextEditingController(text: '22');
  final user = TextEditingController(text: 'root');
  final password = TextEditingController();
  String platform = 'linux';
  int groupId = 0;
  bool install = true;
  bool busy = false;

  @override
  void dispose() {
    agentId.dispose();
    host.dispose();
    port.dispose();
    user.dispose();
    password.dispose();
    super.dispose();
  }

  Future<void> submit() async {
    setState(() => busy = true);
    try {
      await widget.session.guard((api) async {
        await api.post('/api/host/registerHost', body: {
          'agentId': agentId.text.trim(),
          'projectGroupId': groupId,
          'platform': platform,
        });
        if (platform == 'linux' && install) {
          await api.post('/api/host/installLinux', timeout: const Duration(seconds: 80), body: {
            'agentId': agentId.text.trim(),
            'host': host.text.trim(),
            'port': int.tryParse(port.text.trim()) ?? 22,
            'user': user.text.trim(),
            'password': password.text,
            'server': widget.session.baseUrl,
          });
        }
      });
      if (mounted) Navigator.pop(context, true);
    } on ApiException catch (error) {
      if (mounted) showMessage(context, error);
    } catch (error) {
      if (mounted) showMessage(context, error);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final inset = MediaQuery.of(context).viewInsets.bottom;
    return Padding(
      padding: EdgeInsets.fromLTRB(16, 16, 16, 16 + inset),
      child: SingleChildScrollView(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text('添加主机', style: Theme.of(context).textTheme.titleLarge),
            const SizedBox(height: 12),
            TextField(controller: agentId, decoration: const InputDecoration(labelText: '主机标识', border: OutlineInputBorder())),
            const SizedBox(height: 12),
            DropdownButtonFormField<String>(
              initialValue: platform,
              decoration: const InputDecoration(labelText: '系统', border: OutlineInputBorder()),
              items: const [
                DropdownMenuItem(value: 'linux', child: Text('Linux')),
                DropdownMenuItem(value: 'windows', child: Text('Windows')),
              ],
              onChanged: (value) => setState(() => platform = value ?? platform),
            ),
            const SizedBox(height: 12),
            DropdownButtonFormField<int>(
              initialValue: groupId,
              decoration: const InputDecoration(labelText: '项目组', border: OutlineInputBorder()),
              items: [
                const DropdownMenuItem(value: 0, child: Text('默认分组')),
                ...widget.groups.map((group) => DropdownMenuItem(value: group.id, child: Text(group.name))),
              ],
              onChanged: (value) => setState(() => groupId = value ?? 0),
            ),
            if (platform == 'linux') ...[
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: const Text('注册后通过 SSH 安装 Agent'),
                value: install,
                onChanged: (value) => setState(() => install = value),
              ),
              if (install) ...[
                TextField(controller: host, decoration: const InputDecoration(labelText: 'SSH 地址', border: OutlineInputBorder())),
                const SizedBox(height: 12),
                TextField(controller: port, keyboardType: TextInputType.number, decoration: const InputDecoration(labelText: 'SSH 端口', border: OutlineInputBorder())),
                const SizedBox(height: 12),
                TextField(controller: user, decoration: const InputDecoration(labelText: 'SSH 账号', border: OutlineInputBorder())),
                const SizedBox(height: 12),
                TextField(controller: password, obscureText: true, decoration: const InputDecoration(labelText: 'SSH 密码', border: OutlineInputBorder())),
              ],
            ] else
              const Padding(
                padding: EdgeInsets.symmetric(vertical: 12),
                child: Text('Windows 主机注册后，请在网页控制台复制安装命令。'),
              ),
            const SizedBox(height: 12),
            FilledButton(onPressed: busy ? null : submit, child: Text(busy ? '正在提交' : '保存')),
          ],
        ),
      ),
    );
  }
}
