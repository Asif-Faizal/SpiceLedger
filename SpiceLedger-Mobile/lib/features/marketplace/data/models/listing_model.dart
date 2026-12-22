import '../../../../core/json/decimal_converter.dart';
import '../../domain/entities/listing_entity.dart';

ListingEntity listingFromJson(Map<String, dynamic> json) => ListingEntity(
  id: json['id'] as String,
  productName: json['productName'] as String,
  gradeName: json['gradeName'] as String,
  sellerName: json['sellerName'] as String,
  sellerCity: json['sellerCity'] as String,
  quantity: parseDecimal(json['quantity']),
  minPrice: parseDecimalOrNull(json['minPrice']),
  status: ListingStatus.values.byName(json['status'] as String),
  ended: json['ended'] as bool,
  expiresAt: _instantOrNull(json['expiresAt']),
  bidCount: json['bidCount'] as int,
  highestBid: parseDecimalOrNull(json['highestBid']),
  isMine: json['isMine'] as bool,
  isHighestBidder: json['isHighestBidder'] as bool,
  myBestBid: parseDecimalOrNull(json['myBestBid']),
  buyerName: json['buyerName'] as String?,
  lots: _list(json['lots'])
      .map(
        (lot) => ListingLotEntity(
          purchaseDate: DateTime.parse(lot['purchaseDate'] as String),
          quantity: parseDecimal(lot['quantity']),
        ),
      )
      .toList(),
  bids: _list(json['bids'])
      .map(
        (bid) => BidEntity(
          id: bid['id'] as String,
          price: parseDecimal(bid['price']),
          createdAt: DateTime.parse(bid['createdAt'] as String).toLocal(),
          isMine: bid['isMine'] as bool,
          bidderName: bid['bidderName'] as String?,
        ),
      )
      .toList(),
);

SellableLotEntity sellableLotFromJson(Map<String, dynamic> json) =>
    SellableLotEntity(
      buyLotId: json['buyLotId'] as String,
      purchaseDate: DateTime.parse(json['purchaseDate'] as String),
      purchasePrice: parseDecimal(json['purchasePrice']),
      reservedQty: parseDecimal(json['reservedQty']),
      availableQty: parseDecimal(json['availableQty']),
    );

Map<String, dynamic> newListingToJson(NewListing listing) => {
  'spiceGradeId': listing.spiceGradeId,
  'lots': [
    for (final entry in listing.quantities.entries)
      {'buyLotId': entry.key, 'quantity': entry.value},
  ],
  if (listing.minPrice != null) 'minPrice': listing.minPrice,
  if (listing.expiresAt != null)
    'expiresAt': listing.expiresAt!.toUtc().toIso8601String(),
  'idempotencyKey': listing.idempotencyKey,
};

DateTime? _instantOrNull(Object? value) =>
    value == null ? null : DateTime.parse(value as String).toLocal();

Iterable<Map<String, dynamic>> _list(Object? value) => (value as List? ?? [])
    .map((item) => Map<String, dynamic>.from(item as Map));
