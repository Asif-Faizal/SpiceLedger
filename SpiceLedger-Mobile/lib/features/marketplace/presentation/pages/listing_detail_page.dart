import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import '../../../../core/di/injection.dart';
import '../../../../core/theme/app_theme.dart';
import '../../../../core/theme/components/buttons.dart';
import '../../../../core/theme/components/snackbars.dart';
import '../../../../core/utils/trade_format.dart';
import '../../domain/entities/listing_entity.dart';
import '../cubit/listing_detail_cubit.dart';
import '../widgets/listing_widgets.dart';
import '../widgets/marketplace_format.dart';

class ListingDetailPage extends StatelessWidget {
  final String listingId;

  const ListingDetailPage({super.key, required this.listingId});

  @override
  Widget build(BuildContext context) {
    return BlocProvider(
      create: (_) => getIt<ListingDetailCubit>(param1: listingId)..start(),
      child: const ListingDetailView(),
    );
  }
}

class ListingDetailView extends StatelessWidget {
  const ListingDetailView({super.key});

  @override
  Widget build(BuildContext context) {
    final cubit = context.read<ListingDetailCubit>();
    return Scaffold(
      appBar: AppBar(title: const Text('Listing')),
      body: BlocBuilder<ListingDetailCubit, ListingDetailState>(
        builder: (context, state) {
          final listing = state.listing;
          if (listing == null) {
            return state.loadError == null
                ? const Center(child: CircularProgressIndicator())
                : CenteredMessage(state.loadError!, onAction: cubit.refresh);
          }
          return RefreshIndicator(
            onRefresh: cubit.refresh,
            child: ListView(
              physics: const AlwaysScrollableScrollPhysics(),
              padding: const EdgeInsets.all(16),
              children: [
                _Header(listing: listing),
                const SizedBox(height: 24),
                Text(
                  'Stock by purchase date',
                  style: Theme.of(context).textTheme.titleSmall,
                ),
                const SizedBox(height: 8),
                PurchaseLotRows(lots: listing.lots),
                const SizedBox(height: 24),
                if (listing.acceptsBids)
                  _BidForm(listing: listing, busy: state.busy),
                if (listing.isMine && listing.isOpen)
                  _SellerActions(listing: listing, busy: state.busy),
                _Bids(bids: listing.bids),
              ],
            ),
          );
        },
      ),
    );
  }
}

class _Header extends StatelessWidget {
  final ListingEntity listing;

  const _Header({required this.listing});

  @override
  Widget build(BuildContext context) {
    final text = Theme.of(context).textTheme;
    final standing = viewerStanding(listing);
    final highest = listing.highestBid;
    final minimum = listing.minPrice;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(listing.title, style: text.titleLarge),
        const SizedBox(height: 4),
        Text(
          listing.isMine ? 'Your listing' : 'Sold by ${sellerLine(listing)}',
          style: text.bodySmall,
        ),
        const SizedBox(height: 16),
        Container(
          padding: const EdgeInsets.all(12),
          color: AppColors.lightGray,
          child: Column(
            children: [
              _Fact('Total quantity', formatKg(listing.quantity)),
              if (minimum != null) _Fact('Minimum bid', formatPerKg(minimum)),
              _Fact(
                listing.status == ListingStatus.sold
                    ? 'Sold for'
                    : 'Highest bid',
                highest == null ? 'No bids yet' : formatPerKg(highest),
              ),
              if (highest != null)
                _Fact(
                  'Total at this price',
                  formatRupees(highest * listing.quantity),
                ),
              if (listing.buyerName != null)
                _Fact(
                  listing.status == ListingStatus.sold
                      ? 'Buyer'
                      : 'Highest bidder',
                  listing.buyerName!,
                ),
              _Fact('Status', listingTiming(listing, DateTime.now())),
              if (listing.isOpen && listing.expiresAt != null)
                _Fact('Closes at', formatMoment(listing.expiresAt!)),
            ],
          ),
        ),
        if (standing != null) ...[
          const SizedBox(height: 12),
          Text(
            standing.text,
            style: text.labelLarge?.copyWith(color: standing.color),
          ),
        ],
      ],
    );
  }
}

class _Fact extends StatelessWidget {
  final String label;
  final String value;

  const _Fact(this.label, this.value);

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 4),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(label, style: const TextStyle(color: AppColors.neutralGray)),
          const SizedBox(width: 16),
          Expanded(
            child: Text(
              value,
              textAlign: TextAlign.end,
              style: const TextStyle(fontWeight: FontWeight.w600),
            ),
          ),
        ],
      ),
    );
  }
}

class _BidForm extends StatefulWidget {
  final ListingEntity listing;
  final bool busy;

  const _BidForm({required this.listing, required this.busy});

  @override
  State<_BidForm> createState() => _BidFormState();
}

class _BidFormState extends State<_BidForm> {
  final _price = TextEditingController();
  String? _error;

  @override
  void dispose() {
    _price.dispose();
    super.dispose();
  }

  String? _validate(String? amount) {
    if (amount == null) return 'Enter a price per kg';
    final price = double.parse(amount);
    final highest = widget.listing.highestBid;
    final minimum = widget.listing.minPrice;
    if (highest != null && price <= highest) {
      return 'Bid more than ${formatPerKg(highest)}';
    }
    if (minimum != null && price < minimum) {
      return 'Bid at least ${formatPerKg(minimum)}';
    }
    return null;
  }

  Future<void> _submit() async {
    final amount = parseAmount(_price.text);
    final error = _validate(amount);
    setState(() => _error = error);
    if (error != null) return;
    final cubit = context.read<ListingDetailCubit>();
    final total = double.parse(amount!) * widget.listing.quantity;
    final confirmed = await _confirm(
      context,
      title: 'Bid ${formatPerKg(double.parse(amount))}?',
      body:
          'If you win, ${formatKg(widget.listing.quantity)} is added to your '
          'stock for ${formatRupees(total)}. You cannot take a bid back.',
      action: 'Place bid',
    );
    if (!confirmed) return;
    final failure = await cubit.placeBid(amount);
    if (!mounted) return;
    if (failure == null) {
      _price.clear();
      showSuccessSnackbar(context, 'Bid placed');
    } else {
      showErrorSnackbar(context, failure);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 24),
      child: Column(
        children: [
          Semantics(
            container: true,
            child: TextField(
              controller: _price,
              enabled: !widget.busy,
              keyboardType: const TextInputType.numberWithOptions(
                decimal: true,
              ),
              decoration: InputDecoration(
                labelText: 'Your bid per kg',
                prefixText: '₹ ',
                errorText: _error,
              ),
              onSubmitted: (_) => _submit(),
            ),
          ),
          const SizedBox(height: 12),
          PrimaryButton(
            label: 'Place bid',
            trailingIcon: Icons.gavel,
            onPressed: widget.busy ? null : _submit,
          ),
        ],
      ),
    );
  }
}

class _SellerActions extends StatelessWidget {
  final ListingEntity listing;
  final bool busy;

  const _SellerActions({required this.listing, required this.busy});

  Future<void> _sell(BuildContext context) async {
    final cubit = context.read<ListingDetailCubit>();
    final highest = listing.highestBid!;
    final confirmed = await _confirm(
      context,
      title: 'Sell to the highest bidder?',
      body:
          '${formatKg(listing.quantity)} goes to '
          '${listing.buyerName ?? 'the highest bidder'} at '
          '${formatPerKg(highest)}, or more if a higher bid has just arrived. '
          'This cannot be undone.',
      action: 'Close deal',
    );
    if (!confirmed) return;
    final failure = await cubit.sell();
    if (context.mounted) _report(context, failure, 'Deal closed');
  }

  Future<void> _withdraw(BuildContext context) async {
    final cubit = context.read<ListingDetailCubit>();
    final confirmed = await _confirm(
      context,
      title: 'Withdraw this listing?',
      body: 'All bids are dropped and the stock is yours to sell again.',
      action: 'Withdraw',
    );
    if (!confirmed) return;
    final failure = await cubit.withdraw();
    if (context.mounted) _report(context, failure, 'Listing withdrawn');
  }

  void _report(BuildContext context, String? failure, String success) {
    if (failure == null) {
      showSuccessSnackbar(context, success);
    } else {
      showErrorSnackbar(context, failure);
    }
  }

  @override
  Widget build(BuildContext context) {
    final hasBids = listing.highestBid != null;
    return Padding(
      padding: const EdgeInsets.only(bottom: 24),
      child: Column(
        children: [
          if (hasBids)
            PrimaryButton(
              label: 'Close deal at ${formatPerKg(listing.highestBid!)}',
              trailingIcon: Icons.check,
              onPressed: busy ? null : () => _sell(context),
            ),
          // After the end time the highest bid has won.
          if (!(listing.ended && hasBids)) ...[
            const SizedBox(height: 8),
            SecondaryButton(
              label: 'Withdraw listing',
              onPressed: busy ? null : () => _withdraw(context),
            ),
          ],
        ],
      ),
    );
  }
}

class _Bids extends StatelessWidget {
  final List<BidEntity> bids;

  const _Bids({required this.bids});

  @override
  Widget build(BuildContext context) {
    if (bids.isEmpty) return const SizedBox.shrink();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text('Bids', style: Theme.of(context).textTheme.titleSmall),
        const SizedBox(height: 8),
        for (final bid in bids)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 6),
            child: Row(
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        bid.isMine
                            ? 'You'
                            : bid.bidderName ?? 'Another merchant',
                      ),
                      Text(
                        formatMoment(bid.createdAt),
                        style: Theme.of(context).textTheme.bodySmall,
                      ),
                    ],
                  ),
                ),
                Text(
                  formatPerKg(bid.price),
                  style: const TextStyle(fontWeight: FontWeight.w600),
                ),
              ],
            ),
          ),
      ],
    );
  }
}

Future<bool> _confirm(
  BuildContext context, {
  required String title,
  required String body,
  required String action,
}) async {
  final confirmed = await showDialog<bool>(
    context: context,
    builder: (context) => AlertDialog(
      title: Text(title),
      content: Text(body),
      actions: [
        TextButton(
          onPressed: () => Navigator.pop(context, false),
          child: const Text('Go back'),
        ),
        TextButton(
          onPressed: () => Navigator.pop(context, true),
          child: Text(
            action,
            style: const TextStyle(color: AppColors.blueAccent),
          ),
        ),
      ],
    ),
  );
  return confirmed ?? false;
}
