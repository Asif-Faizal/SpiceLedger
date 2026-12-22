import 'package:flutter_test/flutter_test.dart';
import 'package:spice_ledger/core/error/failures.dart';
import 'package:spice_ledger/features/marketplace/domain/entities/listing_entity.dart';
import 'package:spice_ledger/features/marketplace/domain/usecases/marketplace_usecases.dart';
import 'package:spice_ledger/features/marketplace/presentation/cubit/create_listing_cubit.dart';
import 'package:spice_ledger/features/marketplace/presentation/cubit/listings_cubit.dart';
import 'package:spice_ledger/features/merchant/domain/usecases/merchant_market_usecases.dart';

import 'fakes.dart';

void main() {
  late FakeMarketplaceRepository repository;

  setUp(() => repository = FakeMarketplaceRepository());

  group('CreateListingCubit', () {
    late CreateListingCubit cubit;

    setUp(() async {
      final merchant = FakeMerchantRepository();
      cubit = CreateListingCubit(
        GetMerchantProductsUseCase(merchant),
        GetMerchantPositionsUseCase(merchant),
        GetSellableLotsUseCase(repository),
        CreateListingUseCase(repository),
      );
      await cubit.load();
    });

    tearDown(() => cubit.close());

    test('offers only grades in stock', () {
      expect(cubit.state.grades, const [StockGrade('g1', 'Pepper · A')]);
      expect(cubit.state.gradeId, 'g1');
    });

    test('reuses the key only when the same listing is sent again', () async {
      repository.failure = const NetworkFailure('timeout');
      expect(await cubit.submit(quantities: {'a': '1'}), 'timeout');
      repository.failure = null;
      expect(await cubit.submit(quantities: {'a': '1'}), isNull);
      expect(await cubit.submit(quantities: {'a': '2'}), isNull);

      final keys = repository.created.map((l) => l.idempotencyKey).toList();
      expect(keys[1], keys[0]);
      expect(keys[2], isNot(keys[0]));
    });
  });

  group('ListingsCubit', () {
    test('adds the next page without repeating listings', () async {
      final cubit = ListingsCubit(
        GetListingsUseCase(repository),
        ListingScope.open,
      );
      addTearDown(cubit.close);
      repository.pages
        ..add([for (var i = 0; i < 20; i++) listing(id: '$i')])
        ..add([listing(id: '19'), listing(id: '20')]);

      await cubit.refresh();
      expect(cubit.state.hasMore, isTrue);
      await cubit.loadMore();

      expect(repository.skips, [0, 20]);
      expect(cubit.state.listings, hasLength(21));
      expect(cubit.state.hasMore, isFalse);
    });

    test('keeps the loaded listings when a refresh fails', () async {
      final cubit = ListingsCubit(
        GetListingsUseCase(repository),
        ListingScope.open,
      );
      addTearDown(cubit.close);
      repository.pages.add([listing()]);
      await cubit.refresh();
      repository.failure = const NetworkFailure('offline');
      await cubit.refresh();

      expect(cubit.state.listings, hasLength(1));
      expect(cubit.state.error, 'offline');
    });
  });
}
