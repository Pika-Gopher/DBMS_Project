import 'package:flutter/material.dart';

/// Confirms changes to selected or rejected applications with a shared reason.
class StatusCorrectionDialog extends StatefulWidget {
  const StatusCorrectionDialog({super.key, required this.applicants});

  final List<String> applicants;

  @override
  State<StatusCorrectionDialog> createState() => _StatusCorrectionDialogState();
}

class _StatusCorrectionDialogState extends State<StatusCorrectionDialog> {
  final _confirmation = TextEditingController();
  final _reason = TextEditingController();
  String? _error;

  @override
  void dispose() {
    _confirmation.dispose();
    _reason.dispose();
    super.dispose();
  }

  void _submit() {
    if (_reason.text.trim().isEmpty || _confirmation.text != 'CONFIRM') {
      setState(() => _error = 'Enter a reason and type CONFIRM exactly.');
      return;
    }
    Navigator.pop(context, {
      'confirmation': _confirmation.text,
      'reason': _reason.text.trim(),
    });
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
        title: const Text('Confirm final-status corrections'),
        content: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Text('These applicants already have a final status. Review them before changing it:'),
              ...widget.applicants.map(Text.new),
              TextField(controller: _reason, decoration: const InputDecoration(labelText: 'Reason (required)'), maxLines: 2),
              TextField(controller: _confirmation, decoration: const InputDecoration(labelText: 'Type CONFIRM')),
              if (_error != null) Text(_error!, style: TextStyle(color: Theme.of(context).colorScheme.error)),
            ],
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context), child: const Text('Cancel')),
          TextButton(onPressed: _submit, child: const Text('Confirm')),
        ],
      );
}
