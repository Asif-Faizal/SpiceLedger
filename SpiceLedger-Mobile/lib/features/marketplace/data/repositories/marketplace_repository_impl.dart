import 'package:dartz/dartz.dart';
import 'package:injectable/injectable.dart';
import '../../../../core/error/failures.dart';
import '../../../../core/network/error_handler.dart';
import '../../domain/entities/listing_entity.dart';
import '../../domain/repositories/marketplace_repository.dart';
import '../datasources/marketplace_remote_data_source.dart';

@LazySingleton(as: MarketplaceRepository)
class MarketplaceRepositoryImpl implements MarketplaceRepository {
  final MarketplaceRemoteDataSource remoteDataSource;

  MarketplaceRepositoryImpl(this.remoteDataSource);

  @override
  Future<Either<Failure, List<ListingEntity>>> getListings(
    ListingScope scope, {
    int skip = 0,
    int take = 20,
  }) =>
      _guard(() => remoteDataSource.getListings(scope, skip: skip, take: take));

  @override
  Future<Either<Failure, ListingEntity>> getListing(String id) =>
      _guard(() => remoteDataSource.getListing(id));

  @override
  Future<Either<Failure, List<SellableLotEntity>>> getSellableLots(
    String spiceGradeId,
  ) => _guard(() => remoteDataSource.getSellableLots(spiceGradeId));

  @override
  Future<Either<Failure, ListingEntity>> createListing(NewListing listing) =>
      _guard(() => remoteDataSource.createListing(listing));

  @override
  Future<Either<Failure, ListingEntity>> placeBid(String id, String price) =>
      _guard(() => remoteDataSource.placeBid(id, price));

  @override
  Future<Either<Failure, ListingEntity>> closeListing(String id) =>
      _guard(() => remoteDataSource.closeListing(id));

  @override
  Future<Either<Failure, ListingEntity>> cancelListing(String id) =>
      _guard(() => remoteDataSource.cancelListing(id));

  Future<Either<Failure, T>> _guard<T>(Future<T> Function() call) async {
    try {
      return Right(await call());
    } catch (e) {
      return Left(ErrorHandler.handle(e));
    }
  }
}
