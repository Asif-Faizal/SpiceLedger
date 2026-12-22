import 'package:equatable/equatable.dart';

enum ListingScope {
  open('OPEN'),
  mine('MINE'),
  bids('BIDS');

  final String wire;
  const ListingScope(this.wire);
}

enum ListingStatus { open, sold, cancelled, expired }

/// The part of a listing that was bought on one date.
class ListingLotEntity extends Equatable {
  final DateTime purchaseDate;
  final double quantity;

  const ListingLotEntity({required this.purchaseDate, required this.quantity});

  @override
  List<Object?> get props => [purchaseDate, quantity];
}

class BidEntity extends Equatable {
  final String id;
  final double price;
  final DateTime createdAt;
  final bool isMine;

  /// Only sent to the seller.
  final String? bidderName;

  const BidEntity({
    required this.id,
    required this.price,
    required this.createdAt,
    required this.isMine,
    this.bidderName,
  });

  @override
  List<Object?> get props => [id, price, createdAt, isMine, bidderName];
}

/// One grade offered as a whole to a single winner. Prices are per kg.
class ListingEntity extends Equatable {
  final String id;
  final String productName;
  final String gradeName;
  final String sellerName;
  final String sellerCity;
  final double quantity;
  final double? minPrice;
  final ListingStatus status;

  /// The expiry time has passed, even if the sale is not booked yet.
  final bool ended;
  final DateTime? expiresAt;
  final int bidCount;
  final double? highestBid;
  final bool isMine;
  final bool isHighestBidder;
  final double? myBestBid;

  /// The highest bidder. Only sent to the seller.
  final String? buyerName;
  final List<ListingLotEntity> lots;
  final List<BidEntity> bids;

  const ListingEntity({
    required this.id,
    required this.productName,
    required this.gradeName,
    required this.sellerName,
    required this.sellerCity,
    required this.quantity,
    this.minPrice,
    required this.status,
    required this.ended,
    this.expiresAt,
    required this.bidCount,
    this.highestBid,
    required this.isMine,
    required this.isHighestBidder,
    this.myBestBid,
    this.buyerName,
    required this.lots,
    required this.bids,
  });

  String get title => '$productName · $gradeName';

  bool get isOpen => status == ListingStatus.open;

  bool get acceptsBids => isOpen && !ended && !isMine;

  @override
  List<Object?> get props => [
    id,
    productName,
    gradeName,
    sellerName,
    sellerCity,
    quantity,
    minPrice,
    status,
    ended,
    expiresAt,
    bidCount,
    highestBid,
    isMine,
    isHighestBidder,
    myBestBid,
    buyerName,
    lots,
    bids,
  ];
}

/// A purchase the merchant still holds, as offered on the create screen.
class SellableLotEntity extends Equatable {
  final String buyLotId;
  final DateTime purchaseDate;
  final double purchasePrice;
  final double reservedQty;
  final double availableQty;

  const SellableLotEntity({
    required this.buyLotId,
    required this.purchaseDate,
    required this.purchasePrice,
    required this.reservedQty,
    required this.availableQty,
  });

  @override
  List<Object?> get props => [
    buyLotId,
    purchaseDate,
    purchasePrice,
    reservedQty,
    availableQty,
  ];
}

/// Amounts are the exact decimal text to send, so they never pass through a
/// double.
class NewListing extends Equatable {
  final String spiceGradeId;

  /// Buy lot id to quantity in kg.
  final Map<String, String> quantities;
  final String? minPrice;
  final DateTime? expiresAt;

  /// Reused when the same listing is sent again after a lost response.
  final String idempotencyKey;

  const NewListing({
    required this.spiceGradeId,
    required this.quantities,
    this.minPrice,
    this.expiresAt,
    required this.idempotencyKey,
  });

  @override
  List<Object?> get props => [
    spiceGradeId,
    quantities,
    minPrice,
    expiresAt,
    idempotencyKey,
  ];
}
