import 'package:equatable/equatable.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:injectable/injectable.dart';
import 'package:uuid/uuid.dart';
import '../../domain/entities/catalog_entity.dart';
import '../../domain/entities/new_purchase_entity.dart';
import '../../domain/usecases/merchant_market_usecases.dart';

class RecordPurchaseState extends Equatable {
  /// Null while loading.
  final List<MerchantProductEntity>? products;
  final bool submitting;
  final String? error;

  const RecordPurchaseState({
    this.products,
    this.submitting = false,
    this.error,
  });

  @override
  List<Object?> get props => [products, submitting, error];
}

@injectable
class RecordPurchaseCubit extends Cubit<RecordPurchaseState> {
  final GetMerchantProductsUseCase _getProducts;
  final RecordPurchaseUseCase _recordPurchase;

  /// The last purchase sent. An identical resend reuses its key, so a lost
  /// response cannot record it twice.
  NewPurchaseEntity? _lastSent;

  RecordPurchaseCubit(this._getProducts, this._recordPurchase)
    : super(const RecordPurchaseState());

  Future<void> load() async {
    emit(const RecordPurchaseState());
    final result = await _getProducts();
    if (isClosed) return;
    emit(
      result.fold(
        (failure) => RecordPurchaseState(error: failure.message),
        (products) => RecordPurchaseState(products: products),
      ),
    );
  }

  /// Returns null on success, or the message to show.
  Future<String?> submit({
    required String spiceGradeId,
    required String quantity,
    required String pricePerKg,
    required DateTime date,
  }) async {
    if (state.submitting) return null;
    NewPurchaseEntity draft(String key) => NewPurchaseEntity(
      spiceGradeId: spiceGradeId,
      quantity: quantity,
      pricePerKg: pricePerKg,
      date: date,
      idempotencyKey: key,
    );
    final previousKey = _lastSent?.idempotencyKey;
    final isResend = previousKey != null && draft(previousKey) == _lastSent;
    final purchase = draft(isResend ? previousKey : const Uuid().v4());
    _lastSent = purchase;

    emit(RecordPurchaseState(products: state.products, submitting: true));
    final result = await _recordPurchase(purchase);
    if (isClosed) return null;
    emit(RecordPurchaseState(products: state.products));
    return result.fold((failure) => failure.message, (_) => null);
  }
}
