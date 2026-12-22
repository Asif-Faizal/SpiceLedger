import 'package:equatable/equatable.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:injectable/injectable.dart';
import 'package:uuid/uuid.dart';
import '../../../merchant/domain/usecases/merchant_market_usecases.dart';
import '../../../merchant/domain/utils/merchant_market_utils.dart';
import '../../domain/entities/listing_entity.dart';
import '../../domain/usecases/marketplace_usecases.dart';

class StockGrade extends Equatable {
  final String id;
  final String label;

  const StockGrade(this.id, this.label);

  @override
  List<Object?> get props => [id, label];
}

class CreateListingState extends Equatable {
  /// Grades the merchant holds. Null while loading.
  final List<StockGrade>? grades;
  final String? gradeId;

  /// Purchases of [gradeId]. Null while loading.
  final List<SellableLotEntity>? lots;
  final bool submitting;
  final String? error;

  const CreateListingState({
    this.grades,
    this.gradeId,
    this.lots,
    this.submitting = false,
    this.error,
  });

  @override
  List<Object?> get props => [grades, gradeId, lots, submitting, error];
}

@injectable
class CreateListingCubit extends Cubit<CreateListingState> {
  final GetMerchantProductsUseCase _getProducts;
  final GetMerchantPositionsUseCase _getPositions;
  final GetSellableLotsUseCase _getLots;
  final CreateListingUseCase _createListing;

  /// The last draft sent. An identical resend reuses its key, so a lost
  /// response cannot create the listing twice.
  NewListing? _lastDraft;

  CreateListingCubit(
    this._getProducts,
    this._getPositions,
    this._getLots,
    this._createListing,
  ) : super(const CreateListingState());

  Future<void> load() async {
    emit(const CreateListingState());
    final products = await _getProducts();
    final positions = await _getPositions();
    if (isClosed) return;
    final error =
        products.fold((f) => f.message, (_) => null) ??
        positions.fold((f) => f.message, (_) => null);
    if (error != null) {
      emit(CreateListingState(error: error));
      return;
    }
    final labels = GradeLabelLookup.fromProducts(
      products.getOrElse(() => const []),
    );
    final grades = [
      for (final p in positions.getOrElse(() => const []))
        if (p.totalQty > 0)
          StockGrade(p.spiceGradeId, labels.labelFor(p.spiceGradeId)),
    ]..sort((a, b) => a.label.compareTo(b.label));
    emit(CreateListingState(grades: grades));
    if (grades.length == 1) await selectGrade(grades.single.id);
  }

  Future<void> selectGrade(String gradeId) async {
    emit(CreateListingState(grades: state.grades, gradeId: gradeId));
    final result = await _getLots(gradeId);
    if (isClosed || state.gradeId != gradeId) return;
    emit(
      result.fold(
        (failure) => CreateListingState(
          grades: state.grades,
          gradeId: gradeId,
          error: failure.message,
        ),
        (lots) => CreateListingState(
          grades: state.grades,
          gradeId: gradeId,
          lots: lots,
        ),
      ),
    );
  }

  /// Returns null on success, or the message to show.
  Future<String?> submit({
    required Map<String, String> quantities,
    String? minPrice,
    DateTime? expiresAt,
  }) async {
    if (state.submitting) return null;
    NewListing draft(String key) => NewListing(
      spiceGradeId: state.gradeId!,
      quantities: quantities,
      minPrice: minPrice,
      expiresAt: expiresAt,
      idempotencyKey: key,
    );
    final previousKey = _lastDraft?.idempotencyKey;
    final isResend = previousKey != null && draft(previousKey) == _lastDraft;
    final listing = draft(isResend ? previousKey : const Uuid().v4());
    _lastDraft = listing;

    final before = state;
    emit(
      CreateListingState(
        grades: before.grades,
        gradeId: before.gradeId,
        lots: before.lots,
        submitting: true,
      ),
    );
    final result = await _createListing(listing);
    if (isClosed) return null;
    emit(before);
    return result.fold((failure) => failure.message, (_) => null);
  }
}
