import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import '../../../../core/di/injection.dart';
import '../../../../core/theme/app_theme.dart';
import '../../../../core/theme/components/snackbars.dart';
import '../../../merchant/presentation/widgets/refresh_on_tab_selected.dart';
import '../../domain/entities/listing_entity.dart';
import '../cubit/listings_cubit.dart';
import '../widgets/listing_widgets.dart';
import 'create_listing_page.dart';
import 'listing_detail_page.dart';

const _tabs = [
  (
    scope: ListingScope.open,
    label: 'Browse',
    empty: 'No other merchant has stock listed right now.',
  ),
  (
    scope: ListingScope.mine,
    label: 'My listings',
    empty: 'You have not listed any stock yet.',
  ),
  (
    scope: ListingScope.bids,
    label: 'My bids',
    empty: 'You have not placed any bids yet.',
  ),
];

class MarketplacePage extends StatefulWidget {
  const MarketplacePage({super.key});

  @override
  State<MarketplacePage> createState() => _MarketplacePageState();
}

class _MarketplacePageState extends State<MarketplacePage>
    with SingleTickerProviderStateMixin {
  late final _controller = TabController(length: _tabs.length, vsync: this)
    ..addListener(_onTabChanged);
  late final _cubits = [
    for (final tab in _tabs) getIt<ListingsCubit>(param1: tab.scope)..refresh(),
  ];

  void _onTabChanged() {
    if (!_controller.indexIsChanging) _cubits[_controller.index].refresh();
  }

  void _refreshAll() {
    for (final cubit in _cubits) {
      cubit.refresh();
    }
  }

  @override
  void dispose() {
    _controller.dispose();
    for (final cubit in _cubits) {
      cubit.close();
    }
    super.dispose();
  }

  Future<void> _create() async {
    final created = await Navigator.push<bool>(
      context,
      MaterialPageRoute(builder: (_) => const CreateListingPage()),
    );
    if (created != true || !mounted) return;
    showSuccessSnackbar(context, 'Your stock is on the marketplace');
    _controller.animateTo(1);
    _refreshAll();
  }

  Future<void> _open(ListingEntity listing) async {
    await Navigator.push<void>(
      context,
      MaterialPageRoute(
        builder: (_) => ListingDetailPage(listingId: listing.id),
      ),
    );
    if (mounted) _refreshAll();
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      floatingActionButton: FloatingActionButton.extended(
        heroTag: 'list-stock',
        onPressed: _create,
        backgroundColor: AppColors.blueAccent,
        foregroundColor: AppColors.white,
        icon: const Icon(Icons.add, color: AppColors.white),
        label: const Text('List stock'),
      ),
      body: RefreshOnTabSelected(
        index: 2,
        onSelected: _refreshAll,
        child: Column(
          children: [
            TabBar(
              controller: _controller,
              tabs: [for (final tab in _tabs) Tab(text: tab.label)],
            ),
            Expanded(
              child: TabBarView(
                controller: _controller,
                children: [
                  for (final (i, tab) in _tabs.indexed)
                    BlocProvider.value(
                      value: _cubits[i],
                      child: _ListingsTab(
                        emptyMessage: tab.empty,
                        onOpen: _open,
                      ),
                    ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _ListingsTab extends StatelessWidget {
  final String emptyMessage;
  final ValueChanged<ListingEntity> onOpen;

  const _ListingsTab({required this.emptyMessage, required this.onOpen});

  @override
  Widget build(BuildContext context) {
    final cubit = context.read<ListingsCubit>();
    return BlocConsumer<ListingsCubit, ListingsState>(
      listenWhen: (_, state) => state.error != null && state.listings != null,
      listener: (context, state) => showErrorSnackbar(context, state.error!),
      builder: (context, state) {
        final listings = state.listings;
        if (listings == null && state.error == null) {
          return const Center(child: CircularProgressIndicator());
        }
        return RefreshIndicator(
          onRefresh: cubit.refresh,
          child: listings == null
              ? CenteredMessage(state.error!, onAction: cubit.refresh)
              : listings.isEmpty
              ? CenteredMessage(emptyMessage)
              : ListView.separated(
                  physics: const AlwaysScrollableScrollPhysics(),
                  // Room for the button below the last card.
                  padding: const EdgeInsets.fromLTRB(16, 16, 16, 88),
                  itemCount: listings.length + (state.hasMore ? 1 : 0),
                  separatorBuilder: (_, _) => const SizedBox(height: 12),
                  itemBuilder: (context, index) {
                    if (index == listings.length) {
                      WidgetsBinding.instance.addPostFrameCallback(
                        (_) => cubit.loadMore(),
                      );
                      return const Center(child: CircularProgressIndicator());
                    }
                    final listing = listings[index];
                    return ListingCard(
                      listing: listing,
                      onTap: () => onOpen(listing),
                    );
                  },
                ),
        );
      },
    );
  }
}
