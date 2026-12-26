import 'package:flutter/material.dart';

import '../api/models.dart';

Future<Rule?> editRule(BuildContext context, {Rule? initial, required String direction}) {
  return showModalBottomSheet<Rule>(
    context: context,
    isScrollControlled: true,
    builder: (context) => RuleEditor(initial: initial, direction: direction),
  );
}

class RuleEditor extends StatefulWidget {
  const RuleEditor({super.key, this.initial, required this.direction});

  final Rule? initial;
  final String direction;

  @override
  State<RuleEditor> createState() => _RuleEditorState();
}

class _RuleEditorState extends State<RuleEditor> {
  late String action;
  late String protocol;
  late final TextEditingController priority;
  late final TextEditingController ports;
  late final TextEditingController cidr;
  late final TextEditingController description;

  @override
  void initState() {
    super.initState();
    final rule = widget.initial;
    action = rule?.action ?? 'allow';
    protocol = rule?.protocol ?? 'tcp';
    priority = TextEditingController(text: '${rule?.priority ?? 100}');
    ports = TextEditingController(text: rule == null ? '' : rule.portLabel == '全部' ? '' : rule.portLabel);
    cidr = TextEditingController(text: rule?.cidr ?? '0.0.0.0/0');
    description = TextEditingController(text: rule?.description ?? '');
  }

  @override
  void dispose() {
    priority.dispose();
    ports.dispose();
    cidr.dispose();
    description.dispose();
    super.dispose();
  }

  void save() {
    final needsPort = protocol == 'tcp' || protocol == 'udp';
    var from = 0;
    var to = 0;
    if (needsPort) {
      final parts = ports.text.trim().split(RegExp(r'[-/]'));
      from = int.tryParse(parts.first) ?? 0;
      to = parts.length > 1 ? int.tryParse(parts[1]) ?? 0 : from;
      if (from < 1 || to < from || to > 65535) {
        ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('请填写有效端口，例如 22 或 8000-9000')));
        return;
      }
    }
    final rank = int.tryParse(priority.text.trim()) ?? 0;
    if (rank < 1 || rank > 100) {
      ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('优先级须为 1 到 100')));
      return;
    }
    Navigator.pop(
      context,
      Rule(
        id: widget.initial?.id ?? 0,
        direction: widget.direction,
        action: action,
        priority: rank,
        protocol: protocol,
        portFrom: from,
        portTo: to,
        cidr: cidr.text.trim(),
        description: description.text.trim(),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final inset = MediaQuery.of(context).viewInsets.bottom;
    return Padding(
      padding: EdgeInsets.fromLTRB(16, 16, 16, 16 + inset),
      child: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(widget.initial == null ? '添加规则' : '编辑规则', style: Theme.of(context).textTheme.titleLarge),
            const SizedBox(height: 12),
            DropdownButtonFormField<String>(
              initialValue: action,
              decoration: const InputDecoration(labelText: '授权策略', border: OutlineInputBorder()),
              items: const [
                DropdownMenuItem(value: 'allow', child: Text('允许')),
                DropdownMenuItem(value: 'deny', child: Text('拒绝')),
              ],
              onChanged: (value) => setState(() => action = value ?? action),
            ),
            const SizedBox(height: 12),
            DropdownButtonFormField<String>(
              initialValue: protocol,
              decoration: const InputDecoration(labelText: '协议', border: OutlineInputBorder()),
              items: const [
                DropdownMenuItem(value: 'all', child: Text('全部')),
                DropdownMenuItem(value: 'tcp', child: Text('TCP')),
                DropdownMenuItem(value: 'udp', child: Text('UDP')),
                DropdownMenuItem(value: 'icmp', child: Text('ICMP')),
              ],
              onChanged: (value) => setState(() => protocol = value ?? protocol),
            ),
            const SizedBox(height: 12),
            TextField(controller: priority, keyboardType: TextInputType.number, decoration: const InputDecoration(labelText: '优先级', border: OutlineInputBorder())),
            if (protocol == 'tcp' || protocol == 'udp') ...[
              const SizedBox(height: 12),
              TextField(controller: ports, decoration: const InputDecoration(labelText: '端口', hintText: '22 或 8000-9000', border: OutlineInputBorder())),
            ],
            const SizedBox(height: 12),
            TextField(controller: cidr, decoration: const InputDecoration(labelText: '授权对象', border: OutlineInputBorder())),
            const SizedBox(height: 12),
            TextField(controller: description, decoration: const InputDecoration(labelText: '描述', border: OutlineInputBorder())),
            const SizedBox(height: 16),
            FilledButton(onPressed: save, child: const Text('保存并立即生效')),
          ],
        ),
      ),
    );
  }
}

class RuleTile extends StatelessWidget {
  const RuleTile({super.key, required this.rule, this.onEdit, this.onDelete, this.subtitle});

  final Rule rule;
  final VoidCallback? onEdit;
  final VoidCallback? onDelete;
  final String? subtitle;

  @override
  Widget build(BuildContext context) {
    final allow = rule.action == 'allow';
    return ListTile(
      contentPadding: const EdgeInsets.symmetric(horizontal: 4),
      title: Text('${allow ? '允许' : '拒绝'} ${rule.protocol.toUpperCase()} ${rule.portLabel}'),
      subtitle: Text([
        '优先级 ${rule.priority}',
        rule.cidr,
        if (rule.description.isNotEmpty) rule.description,
        ?subtitle,
      ].join(' · ')),
      trailing: onEdit == null && onDelete == null
          ? null
          : Wrap(
              children: [
                if (onEdit != null) IconButton(onPressed: onEdit, icon: const Icon(Icons.edit_outlined)),
                if (onDelete != null) IconButton(onPressed: onDelete, icon: const Icon(Icons.delete_outline)),
              ],
            ),
    );
  }
}
