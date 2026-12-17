import 'package:freezed_annotation/freezed_annotation.dart';
import '../../../../core/json/decimal_converter.dart';
import '../../domain/entities/merchant_position_entity.dart';

part 'merchant_position_model.freezed.dart';
part 'merchant_position_model.g.dart';

@freezed
abstract class MerchantPositionModel with _$MerchantPositionModel {
  const factory MerchantPositionModel({
    @JsonKey(name: 'userId') required String userId,
    @JsonKey(name: 'spiceGradeId') required String spiceGradeId,
    @DecimalConverter() required double totalQty,
    @DecimalConverter() required double totalCost,
    @DecimalConverter() required double avgCost,
    @DecimalConverter() required double todayPrice,
    @DecimalConverter() required double realizedPnL,
    @DecimalConverter() required double unrealizedPnL,
    required String updatedAt,
  }) = _MerchantPositionModel;

  factory MerchantPositionModel.fromJson(Map<String, dynamic> json) =>
      _$MerchantPositionModelFromJson(json);
}

extension MerchantPositionModelX on MerchantPositionModel {
  MerchantPositionEntity toEntity() => MerchantPositionEntity(
        userId: userId,
        spiceGradeId: spiceGradeId,
        totalQty: totalQty,
        totalCost: totalCost,
        avgCost: avgCost,
        todayPrice: todayPrice,
        realizedPnL: realizedPnL,
        unrealizedPnL: unrealizedPnL,
        updatedAt: updatedAt,
      );
}
