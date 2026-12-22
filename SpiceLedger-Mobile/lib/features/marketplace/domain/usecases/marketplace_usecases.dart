import 'package:dartz/dartz.dart';
import 'package:injectable/injectable.dart';
import '../../../../core/error/failures.dart';
import '../entities/listing_entity.dart';
import '../repositories/marketplace_repository.dart';

@injectable
class GetListingsUseCase {
  final MarketplaceRepository repository;

  GetListingsUseCase(this.repository);

  Future<Either<Failure, List<ListingEntity>>> call(
    ListingScope scope, {
    int skip = 0,
    int take = 20,
  }) => repository.getListings(scope, skip: skip, take: take);
}

@injectable
class GetListingUseCase {
  final MarketplaceRepository repository;

  GetListingUseCase(this.repository);

  Future<Either<Failure, ListingEntity>> call(String id) =>
      repository.getListing(id);
}

@injectable
class GetSellableLotsUseCase {
  final MarketplaceRepository repository;

  GetSellableLotsUseCase(this.repository);

  Future<Either<Failure, List<SellableLotEntity>>> call(String spiceGradeId) =>
      repository.getSellableLots(spiceGradeId);
}

@injectable
class CreateListingUseCase {
  final MarketplaceRepository repository;

  CreateListingUseCase(this.repository);

  Future<Either<Failure, ListingEntity>> call(NewListing listing) =>
      repository.createListing(listing);
}

@injectable
class PlaceBidUseCase {
  final MarketplaceRepository repository;

  PlaceBidUseCase(this.repository);

  Future<Either<Failure, ListingEntity>> call(String id, String price) =>
      repository.placeBid(id, price);
}

@injectable
class CloseListingUseCase {
  final MarketplaceRepository repository;

  CloseListingUseCase(this.repository);

  Future<Either<Failure, ListingEntity>> call(String id) =>
      repository.closeListing(id);
}

@injectable
class CancelListingUseCase {
  final MarketplaceRepository repository;

  CancelListingUseCase(this.repository);

  Future<Either<Failure, ListingEntity>> call(String id) =>
      repository.cancelListing(id);
}
