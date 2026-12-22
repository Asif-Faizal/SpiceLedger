import 'package:equatable/equatable.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:injectable/injectable.dart';
import '../../domain/entities/listing_entity.dart';
import '../../domain/usecases/marketplace_usecases.dart';

class ListingsState extends Equatable {
  final List<ListingEntity>? listings;
  final String? error;
  final bool hasMore;

  const ListingsState({this.listings, this.error, this.hasMore = false});

  @override
  List<Object?> get props => [listings, error, hasMore];
}

/// One marketplace tab.
@injectable
class ListingsCubit extends Cubit<ListingsState> {
  static const _pageSize = 20;

  final GetListingsUseCase _getListings;
  final ListingScope scope;
  bool _loadingMore = false;
  int _generation = 0;

  ListingsCubit(this._getListings, @factoryParam this.scope)
    : super(const ListingsState());

  Future<void> refresh() async {
    final generation = ++_generation;
    final result = await _getListings(scope, take: _pageSize);
    if (isClosed || generation != _generation) return;
    emit(
      result.fold(
        (failure) =>
            ListingsState(listings: state.listings, error: failure.message),
        (page) =>
            ListingsState(listings: page, hasMore: page.length == _pageSize),
      ),
    );
  }

  Future<void> loadMore() async {
    final current = state.listings;
    if (_loadingMore || !state.hasMore || current == null) return;
    _loadingMore = true;
    final generation = _generation;
    final result = await _getListings(
      scope,
      skip: current.length,
      take: _pageSize,
    );
    _loadingMore = false;
    if (isClosed || generation != _generation) return;
    result.fold((_) {}, (page) {
      // A listing created since the first page shifts the others down.
      final seen = {for (final l in current) l.id};
      emit(
        ListingsState(
          listings: [...current, ...page.where((l) => !seen.contains(l.id))],
          hasMore: page.length == _pageSize,
        ),
      );
    });
  }
}
