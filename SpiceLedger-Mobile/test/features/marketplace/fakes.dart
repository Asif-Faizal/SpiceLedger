import 'package:dartz/dartz.dart';
import 'package:spice_ledger/core/error/failures.dart';
import 'package:spice_ledger/features/marketplace/domain/entities/listing_entity.dart';
import 'package:spice_ledger/features/marketplace/domain/repositories/marketplace_repository.dart';
import 'package:spice_ledger/features/merchant/domain/entities/catalog_entity.dart';
import 'package:spice_ledger/features/merchant/domain/entities/merchant_position_entity.dart';
import 'package:spice_ledger/features/merchant/domain/entities/new_purchase_entity.dart';
import 'package:spice_ledger/features/merchant/domain/repositories/merchant_repository.dart';

ListingEntity listing({
  String id = 'l1',
  ListingStatus status = ListingStatus.open,
  bool ended = false,
  DateTime? expiresAt,
  double? minPrice,
  double? highestBid,
  bool isMine = false,
  bool isHighestBidder = false,
  double? myBestBid,
  String? buyerName,
}) => ListingEntity(
  id: id,
  productName: 'Pepper',
  gradeName: 'A',
  sellerName: 'Ravi Traders',
  sellerCity: 'Kochi',
  quantity: 30,
  minPrice: minPrice,
  status: status,
  ended: ended,
  expiresAt: expiresAt,
  bidCount: highestBid == null ? 0 : 1,
  highestBid: highestBid,
  isMine: isMine,
  isHighestBidder: isHighestBidder,
  myBestBid: myBestBid,
  buyerName: buyerName,
  lots: [
    ListingLotEntity(purchaseDate: DateTime(2026, 12, 1), quantity: 20),
    ListingLotEntity(purchaseDate: DateTime(2026, 12, 9), quantity: 10),
  ],
  bids: const [],
);

class FakeMarketplaceRepository implements MarketplaceRepository {
  /// Pages returned by [getListings], in order.
  final pages = <List<ListingEntity>>[];
  ListingEntity current = listing();
  List<SellableLotEntity> lots = const [];
  Failure? failure;

  final skips = <int>[];
  final created = <NewListing>[];
  final bids = <String>[];
  int closed = 0;
  int cancelled = 0;

  Either<Failure, T> _reply<T>(T value) =>
      failure == null ? Right(value) : Left(failure!);

  @override
  Future<Either<Failure, List<ListingEntity>>> getListings(
    ListingScope scope, {
    int skip = 0,
    int take = 20,
  }) async {
    skips.add(skip);
    return _reply(pages.isEmpty ? const [] : pages.removeAt(0));
  }

  @override
  Future<Either<Failure, ListingEntity>> getListing(String id) async =>
      Right(current);

  @override
  Future<Either<Failure, List<SellableLotEntity>>> getSellableLots(
    String spiceGradeId,
  ) async => _reply(lots);

  @override
  Future<Either<Failure, ListingEntity>> createListing(
    NewListing listing,
  ) async {
    created.add(listing);
    return _reply(current);
  }

  @override
  Future<Either<Failure, ListingEntity>> placeBid(
    String id,
    String price,
  ) async {
    bids.add(price);
    return _reply(current);
  }

  @override
  Future<Either<Failure, ListingEntity>> closeListing(String id) async {
    closed++;
    return _reply(current);
  }

  @override
  Future<Either<Failure, ListingEntity>> cancelListing(String id) async {
    cancelled++;
    return _reply(current);
  }
}

class FakeMerchantRepository implements MerchantRepository {
  final purchases = <NewPurchaseEntity>[];
  Failure? purchaseFailure;

  @override
  Future<Either<Failure, Unit>> recordPurchase(
    NewPurchaseEntity purchase,
  ) async {
    purchases.add(purchase);
    return purchaseFailure == null ? const Right(unit) : Left(purchaseFailure!);
  }

  @override
  Future<Either<Failure, List<MerchantProductEntity>>> getProducts({
    String? date,
    String? search,
  }) async => const Right([
    MerchantProductEntity(
      id: 'p1',
      name: 'Pepper',
      category: '',
      description: '',
      status: 'active',
      grades: [
        MerchantGradeEntity(
          id: 'g1',
          productId: 'p1',
          name: 'A',
          description: '',
          status: 'active',
          price: 0,
        ),
      ],
    ),
  ]);

  @override
  Future<Either<Failure, List<MerchantPositionEntity>>> getPositions() async =>
      Right([_position('g1', 30), _position('sold-out', 0)]);

  MerchantPositionEntity _position(String gradeId, double qty) =>
      MerchantPositionEntity(
        userId: 'u1',
        spiceGradeId: gradeId,
        totalQty: qty,
        totalCost: 0,
        avgCost: 0,
        todayPrice: 0,
        realizedPnL: 0,
        unrealizedPnL: 0,
        updatedAt: '',
      );

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}
