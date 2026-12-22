import 'dart:async';

import 'package:dartz/dartz.dart' show Either;
import 'package:equatable/equatable.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:injectable/injectable.dart';
import '../../../../core/error/failures.dart';
import '../../domain/entities/listing_entity.dart';
import '../../domain/usecases/marketplace_usecases.dart';

class ListingDetailState extends Equatable {
  final ListingEntity? listing;
  final bool busy;
  final String? loadError;

  const ListingDetailState({this.listing, this.busy = false, this.loadError});

  @override
  List<Object?> get props => [listing, busy, loadError];
}

@injectable
class ListingDetailCubit extends Cubit<ListingDetailState> {
  /// Other merchants bid while this screen is open.
  static const refreshInterval = Duration(seconds: 10);

  final GetListingUseCase _getListing;
  final PlaceBidUseCase _placeBid;
  final CloseListingUseCase _closeListing;
  final CancelListingUseCase _cancelListing;
  final String listingId;
  Timer? _timer;

  ListingDetailCubit(
    this._getListing,
    this._placeBid,
    this._closeListing,
    this._cancelListing,
    @factoryParam this.listingId,
  ) : super(const ListingDetailState());

  void start() {
    refresh();
    _timer = Timer.periodic(refreshInterval, (_) => refresh());
  }

  Future<void> refresh() async {
    if (state.busy) return;
    final result = await _getListing(listingId);
    // An action that started meanwhile has newer data on its way.
    if (isClosed || state.busy) return;
    result.fold(
      (failure) {
        if (state.listing == null) {
          emit(ListingDetailState(loadError: failure.message));
        }
      },
      (listing) {
        if (!listing.isOpen) _timer?.cancel();
        emit(ListingDetailState(listing: listing));
      },
    );
  }

  /// Each action returns null on success, or the message to show.
  Future<String?> placeBid(String price) =>
      _run(() => _placeBid(listingId, price));

  Future<String?> sell() => _run(() => _closeListing(listingId));

  Future<String?> withdraw() => _run(() => _cancelListing(listingId));

  Future<String?> _run(
    Future<Either<Failure, ListingEntity>> Function() action,
  ) async {
    if (state.busy) return null;
    emit(ListingDetailState(listing: state.listing, busy: true));
    final result = await action();
    if (isClosed) return null;
    return result.fold(
      (failure) {
        emit(ListingDetailState(listing: state.listing));
        refresh();
        return failure.message;
      },
      (listing) {
        emit(ListingDetailState(listing: listing));
        return null;
      },
    );
  }

  @override
  Future<void> close() {
    _timer?.cancel();
    return super.close();
  }
}
