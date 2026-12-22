import 'package:intl/intl.dart';
import '../../domain/entities/listing_entity.dart';

final _moment = DateFormat('d MMM, h:mm a');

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
