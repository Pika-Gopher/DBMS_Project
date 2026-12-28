import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/recruiter_screens/status_correction_dialog.dart';

void main() {
  testWidgets('requires confirmation and reason before returning a correction', (tester) async {
    Map<String, String>? result;
    await tester.pumpWidget(MaterialApp(home: Scaffold(body: Builder(builder: (context) {
      return TextButton(
        onPressed: () async {
          result = await showDialog<Map<String, String>>(
            context: context,
            builder: (_) => const StatusCorrectionDialog(applicants: ['Test Student: selected → rejected']),
          );
        },
        child: const Text('Open'),
      );
    }))));
    await tester.tap(find.text('Open'));
    await tester.pumpAndSettle();
    expect(find.text('Test Student: selected → rejected'), findsOneWidget);
    await tester.tap(find.text('Confirm'));
    await tester.pump();
    expect(find.text('Enter a reason and type CONFIRM exactly.'), findsOneWidget);
    await tester.enterText(find.byType(TextField).at(0), '  Corrected decision  ');
    await tester.enterText(find.byType(TextField).at(1), 'CONFIRM');
    await tester.tap(find.text('Confirm'));
    await tester.pumpAndSettle();
    expect(result, {'confirmation': 'CONFIRM', 'reason': 'Corrected decision'});
  });
}
