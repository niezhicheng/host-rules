import 'package:flutter/material.dart';

void showMessage(BuildContext context, Object error) {
  final text = error.toString();
  ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(text)));
}

Future<bool> confirm(BuildContext context, String title, String message) async {
  final ok = await showDialog<bool>(
    context: context,
    builder: (context) => AlertDialog(
      title: Text(title),
      content: Text(message),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context, false), child: const Text('取消')),
        FilledButton(onPressed: () => Navigator.pop(context, true), child: const Text('确定')),
      ],
    ),
  );
  return ok == true;
}

class StatusChip extends StatelessWidget {
  const StatusChip(this.label, {super.key, this.tone = ChipTone.neutral});

  final String label;
  final ChipTone tone;

  @override
  Widget build(BuildContext context) {
    final color = switch (tone) {
      ChipTone.good => const Color(0xFF1F8A4C),
      ChipTone.warn => const Color(0xFFB86E00),
      ChipTone.bad => const Color(0xFFB42318),
      ChipTone.neutral => const Color(0xFF475467),
    };
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(999),
      ),
      child: Text(label, style: TextStyle(color: color, fontSize: 12, fontWeight: FontWeight.w600)),
    );
  }
}

enum ChipTone { good, warn, bad, neutral }

class EmptyHint extends StatelessWidget {
  const EmptyHint(this.text, {super.key});

  final String text;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.all(24),
      child: Center(child: Text(text, style: const TextStyle(color: Color(0xFF667085)))),
    );
  }
}

String formatTime(String raw) {
  final parsed = DateTime.tryParse(raw)?.toLocal();
  if (parsed == null) return raw.isEmpty ? '—' : raw;
  String two(int value) => value.toString().padLeft(2, '0');
  return '${parsed.month}-${two(parsed.day)} ${two(parsed.hour)}:${two(parsed.minute)}:${two(parsed.second)}';
}

String platformLabel(String platform) {
  if (platform == 'linux') return 'Linux';
  if (platform == 'windows') return 'Windows';
  return platform.isEmpty ? '—' : platform;
}

String captureLabel(String status) {
  if (status == 'active') return '正常';
  if (status.startsWith('unsupported')) return '不支持';
  if (status.isEmpty) return '未上报';
  return status;
}
