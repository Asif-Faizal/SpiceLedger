import 'package:graphql_flutter/graphql_flutter.dart' hide ErrorHandler;
import 'package:injectable/injectable.dart';
import '../../../../core/error/failures.dart';
import '../../../../core/network/error_handler.dart';
import '../../../../core/network/graphql_error_link.dart';
import '../../domain/entities/listing_entity.dart';
import '../models/listing_model.dart';

abstract class MarketplaceRemoteDataSource {
  Future<List<ListingEntity>> getListings(
    ListingScope scope, {
    required int skip,
    required int take,
  });
  Future<ListingEntity> getListing(String id);
  Future<List<SellableLotEntity>> getSellableLots(String spiceGradeId);
  Future<ListingEntity> createListing(NewListing listing);
  Future<ListingEntity> placeBid(String id, String price);
  Future<ListingEntity> closeListing(String id);
  Future<ListingEntity> cancelListing(String id);
}

const _summaryFields = '''
  id productName gradeName sellerName sellerCity quantity minPrice status ended
  expiresAt bidCount highestBid isMine isHighestBidder myBestBid buyerName
  lots { purchaseDate quantity }
''';

const _detailFields =
    '''
  $_summaryFields
  bids { id price createdAt isMine bidderName }
''';

@LazySingleton(as: MarketplaceRemoteDataSource)
class MarketplaceRemoteDataSourceImpl implements MarketplaceRemoteDataSource {
  final GraphQLClient _client;

  MarketplaceRemoteDataSourceImpl(this._client);

  @override
  Future<List<ListingEntity>> getListings(
    ListingScope scope, {
    required int skip,
    required int take,
  }) async {
    final data = await _query(
      '''
      query MarketplaceListings(\$scope: ListingScope!, \$skip: Int, \$take: Int) {
        marketplaceListings(scope: \$scope, skip: \$skip, take: \$take) { $_summaryFields }
      }''',
      'marketplaceListings',
      {'scope': scope.wire, 'skip': skip, 'take': take},
    );
    return [for (final item in data as List) listingFromJson(_map(item))];
  }

  @override
  Future<ListingEntity> getListing(String id) async {
    final data = await _query(
      '''
      query MarketplaceListing(\$id: ID!) {
        marketplaceListing(id: \$id) { $_detailFields }
      }''',
      'marketplaceListing',
      {'id': id},
      // The listing screen asks for this every few seconds.
      context: const Context().withEntry(const BackgroundRequest()),
    );
    return listingFromJson(_map(data));
  }

  @override
  Future<List<SellableLotEntity>> getSellableLots(String spiceGradeId) async {
    final data = await _query(
      r'''
      query SellableLots($gradeId: ID!) {
        sellableLots(spiceGradeId: $gradeId) {
          buyLotId purchaseDate purchasePrice reservedQty availableQty
        }
      }''',
      'sellableLots',
      {'gradeId': spiceGradeId},
    );
    return [for (final item in data as List) sellableLotFromJson(_map(item))];
  }

  @override
  Future<ListingEntity> createListing(NewListing listing) => _mutate(
    '''
    mutation CreateListing(\$input: CreateListingInput!) {
      createListing(input: \$input) { $_detailFields }
    }''',
    'createListing',
    {'input': newListingToJson(listing)},
  );

  @override
  Future<ListingEntity> placeBid(String id, String price) => _mutate(
    '''
    mutation PlaceBid(\$id: ID!, \$price: Decimal!) {
      placeBid(listingId: \$id, price: \$price) { $_detailFields }
    }''',
    'placeBid',
    {'id': id, 'price': price},
  );

  @override
  Future<ListingEntity> closeListing(String id) => _mutate(
    '''
    mutation CloseListing(\$id: ID!) {
      closeListing(listingId: \$id) { $_detailFields }
    }''',
    'closeListing',
    {'id': id},
  );

  @override
  Future<ListingEntity> cancelListing(String id) => _mutate(
    '''
    mutation CancelListing(\$id: ID!) {
      cancelListing(listingId: \$id) { $_detailFields }
    }''',
    'cancelListing',
    {'id': id},
  );

  Future<Object> _query(
    String document,
    String field,
    Map<String, dynamic> variables, {
    Context? context,
  }) async {
    final result = await _client.query(
      QueryOptions(
        document: gql(document),
        variables: variables,
        context: context,
        fetchPolicy: FetchPolicy.noCache,
      ),
    );
    return _field(result, field);
  }

  Future<ListingEntity> _mutate(
    String document,
    String field,
    Map<String, dynamic> variables,
  ) async {
    final result = await _client.mutate(
      MutationOptions(
        document: gql(document),
        variables: variables,
        fetchPolicy: FetchPolicy.noCache,
      ),
    );
    return listingFromJson(_map(_field(result, field)));
  }

  Object _field(QueryResult result, String field) {
    if (result.hasException) throw ErrorHandler.handle(result.exception!);
    final data = result.data?[field];
    if (data == null) {
      throw const ServerFailure('The marketplace sent an empty response');
    }
    return data as Object;
  }

  Map<String, dynamic> _map(Object? value) =>
      Map<String, dynamic>.from(value! as Map);
}
