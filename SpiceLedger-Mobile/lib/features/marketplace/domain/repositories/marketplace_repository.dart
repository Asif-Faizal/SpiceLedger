import 'package:dartz/dartz.dart';
import '../../../../core/error/failures.dart';
import '../entities/listing_entity.dart';

abstract class MarketplaceRepository {
  Future<Either<Failure, List<ListingEntity>>> getListings(
    ListingScope scope, {
    int skip,
    int take,
  });
  Future<Either<Failure, ListingEntity>> getListing(String id);
  Future<Either<Failure, List<SellableLotEntity>>> getSellableLots(
    String spiceGradeId,
  );
  Future<Either<Failure, ListingEntity>> createListing(NewListing listing);
  Future<Either<Failure, ListingEntity>> placeBid(String id, String price);
  Future<Either<Failure, ListingEntity>> closeListing(String id);
  Future<Either<Failure, ListingEntity>> cancelListing(String id);
}
