import 'package:flutter_test/flutter_test.dart';
import 'package:graphql_flutter/graphql_flutter.dart' hide ErrorHandler;
import 'package:spice_ledger/core/error/failures.dart';
import 'package:spice_ledger/core/network/error_handler.dart';
import 'package:spice_ledger/core/network/graphql_error_link.dart';
import 'package:spice_ledger/core/storage/secure_storage.dart';

class _NoStorage implements EncryptedStorage {
  @override
  dynamic noSuchMethod(Invocation invocation) =>
      fail('the session must not be touched: ${invocation.memberName}');
}

void main() {
  Future<Failure> failureFor(Object error, {Context? context}) async {
    final client = GraphQLClient(
      cache: GraphQLCache(),
      link: GraphQLErrorLink(
        _NoStorage(),
      ).concat(Link.function((request, [_]) => Stream.error(error))),
    );
    final result = await client.query(
      QueryOptions(
        document: gql('{ x }'),
        context: context,
        fetchPolicy: FetchPolicy.noCache,
      ),
    );
    return ErrorHandler.handle(result.exception!);
  }

  test('shows the reason the gateway gives for refusing a request', () async {
    final failure = await failureFor(
      const ServerException(
        statusCode: 400,
        parsedResponse: Response(
          response: {
            'success': false,
            'message': 'bid must be higher than ₹600 per kg',
            'data': null,
          },
        ),
      ),
    );
    expect(failure.message, 'bid must be higher than ₹600 per kg');
  });

  test('a background request that cannot connect keeps the session', () async {
    final failure = await failureFor(
      const ServerException(originalException: 'Connection refused'),
      context: const Context().withEntry(const BackgroundRequest()),
    );
    expect(failure.message, isNotEmpty);
  });
}
