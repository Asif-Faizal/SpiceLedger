import 'package:equatable/equatable.dart';

/// Amounts are the exact decimal text to send, so they never pass through a
/// double.
class NewPurchaseEntity extends Equatable {
  final String spiceGradeId;
  final String quantity;
  final String pricePerKg;
  final DateTime date;

  /// Reused when the same purchase is sent again after a lost response.
  final String idempotencyKey;

  const NewPurchaseEntity({
    required this.spiceGradeId,
    required this.quantity,
    required this.pricePerKg,
    required this.date,
    required this.idempotencyKey,
  });

  @override
  List<Object?> get props => [
    spiceGradeId,
    quantity,
    pricePerKg,
    date,
    idempotencyKey,
  ];
}
