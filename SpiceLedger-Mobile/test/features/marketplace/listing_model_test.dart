import 'package:flutter_test/flutter_test.dart';
import 'package:spice_ledger/core/utils/trade_format.dart';
import 'package:spice_ledger/features/marketplace/data/models/listing_model.dart';
import 'package:spice_ledger/features/marketplace/domain/entities/listing_entity.dart';
import 'package:spice_ledger/features/marketplace/presentation/widgets/marketplace_format.dart';

import 'fakes.dart';

void main() {
  test('parses a listing with decimal strings and hidden bidder', () {
    final l = listingFromJson({
      'id': 'l1',
      'productName': 'Pepper',
      'gradeName': 'A',
      'sellerName': 'Ravi',
      'sellerCity': '',
      'quantity': '12.5',
      'minPrice': null,
      'status': 'open',
      'ended': false,
      'expiresAt': '2026-12-25T06:30:00Z',
      'bidCount': 1,
      'highestBid': '700.25',
      'isMine': false,
      'isHighestBidder': false,
      'myBestBid': null,
      'buyerName': null,
      'lots': [
        {'purchaseDate': '2026-12-01', 'quantity': '12.5'},
      ],
      'bids': [
        {
          'id': 'b1',
          'price': '700.25',
          'createdAt': '2026-12-20T00:00:00Z',
          'isMine': false,
          'bidderName': null,
        },
      ],
    });

    expect(l.quantity, 12.5);
    expect(l.highestBid, 700.25);
    expect(l.minPrice, isNull);
    expect(l.expiresAt!.toUtc(), DateTime.utc(2026, 12, 25, 6, 30));
    expect(l.lots.single.purchaseDate, DateTime(2026, 12));
    expect(l.bids.single.bidderName, isNull);
  });

  test('sends exact amounts and a UTC end time', () {
    final end = DateTime(2026, 12, 25, 12);
    final json = newListingToJson(
      NewListing(
        spiceGradeId: 'g1',
        quantities: const {'lot1': '0.1', 'lot2': '3'},
        expiresAt: end,
        idempotencyKey: 'k',
      ),
    );

    expect(json['lots'], [
      {'buyLotId': 'lot1', 'quantity': '0.1'},
      {'buyLotId': 'lot2', 'quantity': '3'},
    ]);
    expect(json['expiresAt'], endsWith('Z'));
    expect(DateTime.parse(json['expiresAt'] as String), end.toUtc());
    expect(json, isNot(contains('minPrice')));
  });

  test('parseAmount accepts positive amounts with up to 4 decimals', () {
    expect(parseAmount(' 12.5 '), '12.5');
    expect(parseAmount('0.0001'), '0.0001');
    for (final bad in ['', '0', '-1', '1.23456', '1,000', '1e3', 'abc']) {
      expect(parseAmount(bad), isNull, reason: bad);
    }
  });

  test('describes the time left', () {
    final now = DateTime(2026, 12, 22, 10);
    String timing(Duration left, {bool ended = false}) =>
        listingTiming(listing(expiresAt: now.add(left), ended: ended), now);

    expect(timing(const Duration(days: 2, hours: 3)), 'Ends in 2d 3h');
    expect(timing(const Duration(hours: 3, minutes: 5)), 'Ends in 3h 5m');
    expect(timing(const Duration(minutes: 9)), 'Ends in 9m');
    expect(timing(const Duration(seconds: 5)), 'Ends in under a minute');
    expect(timing(Duration.zero, ended: true), 'Closing…');
    expect(
      listingTiming(listing(status: ListingStatus.expired), now),
      'Ended without bids',
    );
  });
}
