import 'package:intl/intl.dart';
import '../../domain/entities/listing_entity.dart';

final _number = NumberFormat('#,##,##0.####', 'en_IN');
final _day = DateFormat('d MMM yyyy');
final _moment = DateFormat('d MMM, h:mm a');

String formatKg(double value) => '${_number.format(value)} kg';

String formatRupees(double value) => '₹${_number.format(value)}';

String formatPerKg(double value) => '${formatRupees(value)}/kg';

String formatPurchaseDate(DateTime date) => _day.format(date);

String formatMoment(DateTime time) => _moment.format(time);

/// "Ends in 2d 3h", or how the listing finished.
String listingTiming(ListingEntity listing, DateTime now) {
  switch (listing.status) {
    case ListingStatus.sold:
      return 'Sold';
    case ListingStatus.cancelled:
      return 'Withdrawn';
    case ListingStatus.expired:
      return 'Ended without bids';
    case ListingStatus.open:
      break;
  }
  final end = listing.expiresAt;
  if (listing.ended) return 'Closing…';
  if (end == null) return 'Open until the seller closes it';
  final left = end.difference(now);
  if (left.inMinutes < 1) return 'Ends in under a minute';
  if (left.inHours < 1) return 'Ends in ${left.inMinutes}m';
  if (left.inDays < 1) {
    return 'Ends in ${left.inHours}h ${left.inMinutes % 60}m';
  }
  return 'Ends in ${left.inDays}d ${left.inHours % 24}h';
}

final _amount = RegExp(r'^\d{1,14}(\.\d{1,4})?$');

/// The exact text to send, or null when it is not a positive amount with at
/// most 4 decimals.
String? parseAmount(String input) {
  final text = input.trim();
  if (!_amount.hasMatch(text) || double.parse(text) <= 0) return null;
  return text;
}
