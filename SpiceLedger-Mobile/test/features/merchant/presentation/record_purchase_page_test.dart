import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:spice_ledger/core/error/failures.dart';
import 'package:spice_ledger/features/merchant/domain/usecases/merchant_market_usecases.dart';
import 'package:spice_ledger/features/merchant/presentation/cubit/record_purchase_cubit.dart';
import 'package:spice_ledger/features/merchant/presentation/pages/record_purchase_page.dart';

import '../../marketplace/fakes.dart';

void main() {
  testWidgets('records a purchase once, even when it is sent again', (
    tester,
  ) async {
    final repository = FakeMerchantRepository();
    bool? result;
    await tester.pumpWidget(
      MaterialApp(
        home: Builder(
          builder: (context) => TextButton(
            onPressed: () async => result = await Navigator.push<bool>(
              context,
              MaterialPageRoute(
                builder: (_) => BlocProvider(
                  create: (_) => RecordPurchaseCubit(
                    GetMerchantProductsUseCase(repository),
                    RecordPurchaseUseCase(repository),
                  )..load(),
                  child: const RecordPurchaseView(),
                ),
              ),
            ),
            child: const Text('open'),
          ),
        ),
      ),
    );
    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();

    await tester.tap(find.text('Choose what you bought'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Pepper · A'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Add to stock'));
    await tester.pump();
    expect(find.text('Enter a quantity'), findsOneWidget);
    expect(find.text('Enter a price'), findsOneWidget);
    expect(repository.purchases, isEmpty);

    await tester.enterText(find.widgetWithText(TextField, 'Quantity'), '12.5');
    await tester.enterText(
      find.widgetWithText(TextField, 'Price per kg'),
      '200',
    );
    await tester.pump();
    expect(find.text('₹2,500'), findsOneWidget);

    repository.purchaseFailure = const NetworkFailure('no connection');
    await tester.tap(find.text('Add to stock'));
    await tester.pump();
    expect(result, isNull);
    repository.purchaseFailure = null;
    await tester.tap(find.text('Add to stock'));
    await tester.pumpAndSettle();
    expect(result, isTrue);

    final [first, second] = repository.purchases;
    expect(second, first);
    expect(first.spiceGradeId, 'g1');
    expect(first.quantity, '12.5');
    expect(first.pricePerKg, '200');
    expect(first.date, DateUtils.dateOnly(DateTime.now()));
  });
}
