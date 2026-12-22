import 'package:flutter/material.dart';
import '../../../../core/theme/app_theme.dart';
import '../../../../core/utils/trade_format.dart';
import '../../domain/entities/listing_entity.dart';
import 'marketplace_format.dart';

/// One row per purchase date: "12 Dec 2026 — 20 kg".
class PurchaseLotRows extends StatelessWidget {
  final List<ListingLotEntity> lots;

  const PurchaseLotRows({super.key, required this.lots});

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        for (final lot in lots)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 3),
            child: Row(
              children: [
                const Icon(
                  Icons.event_outlined,
                  size: 14,
                  color: AppColors.neutralGray,
                ),
                const SizedBox(width: 6),
                Expanded(
                  child: Text(
                    'Bought ${formatPurchaseDate(lot.purchaseDate)}',
                    style: const TextStyle(
                      fontSize: 13,
                      color: AppColors.neutralGray,
                    ),
                  ),
                ),
                Text(
                  formatKg(lot.quantity),
                  style: const TextStyle(
                    fontSize: 13,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ],
            ),
          ),
      ],
    );
  }
}

/// How the viewer stands in this listing. Null when there is nothing to say.
({String text, Color color})? viewerStanding(ListingEntity l) {
  if (l.isMine || l.myBestBid == null) return null;
  final sold = l.status == ListingStatus.sold;
  if (l.isHighestBidder) {
    if (sold) return (text: 'You won', color: AppColors.success);
    if (l.isOpen) {
      return (text: 'You are the highest bidder', color: AppColors.success);
    }
    return null;
  }
  if (sold) return (text: 'You were outbid', color: AppColors.neutralGray);
  if (l.isOpen) return (text: 'You have been outbid', color: AppColors.danger);
  return null;
}

class ListingCard extends StatelessWidget {
  final ListingEntity listing;
  final VoidCallback onTap;

  const ListingCard({super.key, required this.listing, required this.onTap});

  @override
  Widget build(BuildContext context) {
    final l = listing;
    final standing = viewerStanding(l);
    return InkWell(
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.all(12),
        decoration: BoxDecoration(
          border: Border.all(color: AppColors.outline),
          borderRadius: BorderRadius.circular(4),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Expanded(
                  child: Text(
                    l.title,
                    style: Theme.of(context).textTheme.titleSmall,
                  ),
                ),
                const SizedBox(width: 8),
                Text(
                  formatKg(l.quantity),
                  style: Theme.of(context).textTheme.titleSmall,
                ),
              ],
            ),
            if (!l.isMine) ...[
              const SizedBox(height: 2),
              Text(sellerLine(l), style: Theme.of(context).textTheme.bodySmall),
            ],
            const SizedBox(height: 8),
            PurchaseLotRows(lots: l.lots),
            const Divider(height: 20),
            PriceLine(listing: l),
            const SizedBox(height: 4),
            Text(
              listingTiming(l, DateTime.now()),
              style: Theme.of(context).textTheme.bodySmall,
            ),
            if (standing != null) ...[
              const SizedBox(height: 4),
              Text(
                standing.text,
                style: TextStyle(
                  fontSize: 13,
                  fontWeight: FontWeight.w600,
                  color: standing.color,
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

String sellerLine(ListingEntity l) => [
  if (l.sellerName.isNotEmpty) l.sellerName else 'Merchant',
  if (l.sellerCity.isNotEmpty) l.sellerCity,
].join(', ');

class PriceLine extends StatelessWidget {
  final ListingEntity listing;

  const PriceLine({super.key, required this.listing});

  @override
  Widget build(BuildContext context) {
    final highest = listing.highestBid;
    final minimum = listing.minPrice;
    final String label;
    final String value;
    if (highest != null) {
      label = listing.status == ListingStatus.sold
          ? 'Sold for'
          : 'Highest bid · ${listing.bidCount} '
                '${listing.bidCount == 1 ? 'bid' : 'bids'}';
      value = formatPerKg(highest);
    } else {
      label = 'No bids yet';
      value = minimum == null ? '' : 'from ${formatPerKg(minimum)}';
    }
    return Row(
      children: [
        Expanded(child: Text(label)),
        Text(
          value,
          style: const TextStyle(
            fontWeight: FontWeight.w600,
            color: AppColors.blueAccent,
          ),
        ),
      ],
    );
  }
}

/// Keeps short content pull-to-refreshable.
class CenteredMessage extends StatelessWidget {
  final String message;
  final VoidCallback? onAction;
  final String actionLabel;

  const CenteredMessage(
    this.message, {
    super.key,
    this.onAction,
    this.actionLabel = 'Try again',
  });

  @override
  Widget build(BuildContext context) {
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(32, 120, 32, 32),
      children: [
        Text(message, textAlign: TextAlign.center),
        if (onAction != null)
          Center(
            child: TextButton(onPressed: onAction, child: Text(actionLabel)),
          ),
      ],
    );
  }
}
