import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:spice_ledger/features/marketplace/domain/entities/listing_entity.dart';
import 'package:spice_ledger/features/marketplace/domain/usecases/marketplace_usecases.dart';
import 'package:spice_ledger/features/marketplace/presentation/cubit/create_listing_cubit.dart';
import 'package:spice_ledger/features/marketplace/presentation/cubit/listing_detail_cubit.dart';
import 'package:spice_ledger/features/marketplace/presentation/pages/create_listing_page.dart';
import 'package:spice_ledger/features/marketplace/presentation/pages/listing_detail_page.dart';
import 'package:spice_ledger/features/merchant/domain/usecases/merchant_market_usecases.dart';

import 'fakes.dart';

void main() {
  late FakeMarketplaceRepository repository;

  setUp(() => repository = FakeMarketplaceRepository());

  Future<void> pumpDetail(WidgetTester tester, ListingEntity current) async {
    repository.current = current;
    await tester.pumpWidget(
      MaterialApp(
        home: BlocProvider(
          create: (_) => ListingDetailCubit(
            GetListingUseCase(repository),
            PlaceBidUseCase(repository),
            CloseListingUseCase(repository),
            CancelListingUseCase(repository),
            current.id,
          )..start(),
          child: const ListingDetailView(),
        ),
      ),
    );
    await tester.pump();
  }

  testWidgets('shows how much was bought on each date', (tester) async {
    await pumpDetail(tester, listing());

    expect(find.text('30 kg'), findsOneWidget);
    expect(find.text('Bought 1 Dec 2026'), findsOneWidget);
    expect(find.text('20 kg'), findsOneWidget);
    expect(find.text('Bought 9 Dec 2026'), findsOneWidget);
    expect(find.text('10 kg'), findsOneWidget);
  });

  testWidgets('refuses a bid that does not beat the highest', (tester) async {
    await pumpDetail(tester, listing(highestBid: 700));

    await tester.enterText(find.byType(TextField), '700');
    await tester.tap(find.text('Place bid'));
    await tester.pump();
    expect(find.text('Bid more than ₹700/kg'), findsOneWidget);
    expect(repository.bids, isEmpty);

    await tester.enterText(find.byType(TextField), '700.5');
    await tester.tap(find.text('Place bid'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Place bid').last);
    await tester.pumpAndSettle();
    expect(repository.bids, ['700.5']);
  });

  testWidgets('seller closes only after confirming', (tester) async {
    await pumpDetail(
      tester,
      listing(isMine: true, highestBid: 700, buyerName: 'Meera'),
    );
    expect(find.byType(TextField), findsNothing);

    await tester.tap(find.text('Close deal at ₹700/kg'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Go back'));
    await tester.pumpAndSettle();
    expect(repository.closed, 0);

    await tester.tap(find.text('Close deal at ₹700/kg'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Close deal'));
    await tester.pumpAndSettle();
    expect(repository.closed, 1);
  });

  testWidgets('a won listing cannot be withdrawn after it ended', (
    tester,
  ) async {
    await pumpDetail(tester, listing(isMine: true, highestBid: 1, ended: true));
    expect(find.text('Withdraw listing'), findsNothing);
  });

  testWidgets('lists stock from several purchase dates together', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 3000);
    addTearDown(tester.view.reset);
    repository.lots = [
      for (final (id, day, qty) in [('a', 1, 20.0), ('b', 9, 10.0)])
        SellableLotEntity(
          buyLotId: id,
          purchaseDate: DateTime(2026, 12, day),
          purchasePrice: 500,
          reservedQty: 0,
          availableQty: qty,
        ),
    ];
    final merchant = FakeMerchantRepository();
    await tester.pumpWidget(
      MaterialApp(
        home: BlocProvider(
          create: (_) => CreateListingCubit(
            GetMerchantProductsUseCase(merchant),
            GetMerchantPositionsUseCase(merchant),
            GetSellableLotsUseCase(repository),
            CreateListingUseCase(repository),
          )..load(),
          child: const CreateListingView(),
        ),
      ),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.text('Bought 1 Dec 2026'));
    await tester.tap(find.text('Bought 9 Dec 2026'));
    await tester.pump();
    expect(find.text('30 kg'), findsOneWidget);

    final quantities = find.widgetWithText(TextField, 'Quantity to list');
    await tester.enterText(quantities.last, '11');
    await tester.pump();
    await tester.tap(find.text('List on marketplace'));
    await tester.pump();
    expect(find.text('Only 10 kg free'), findsOneWidget);
    expect(repository.created, isEmpty);

    await tester.enterText(quantities.last, '4.5');
    await tester.tap(find.text('No end time'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('OK'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('OK'));
    await tester.pumpAndSettle();
    expect(find.textContaining('Ends '), findsOneWidget);
    await tester.tap(find.text('List on marketplace'));
    await tester.pumpAndSettle();
    expect(repository.created.single.quantities, {'a': '20', 'b': '4.5'});
    expect(repository.created.single.spiceGradeId, 'g1');
    expect(
      repository.created.single.expiresAt!.isAfter(DateTime.now()),
      isTrue,
    );
  });
}
