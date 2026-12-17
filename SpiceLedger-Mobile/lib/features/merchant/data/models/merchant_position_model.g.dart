// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'merchant_position_model.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

_MerchantPositionModel _$MerchantPositionModelFromJson(
  Map<String, dynamic> json,
) => _MerchantPositionModel(
  userId: json['userId'] as String,
  spiceGradeId: json['spiceGradeId'] as String,
  totalQty: const DecimalConverter().fromJson(json['totalQty'] as Object),
  totalCost: const DecimalConverter().fromJson(json['totalCost'] as Object),
  avgCost: const DecimalConverter().fromJson(json['avgCost'] as Object),
  todayPrice: const DecimalConverter().fromJson(json['todayPrice'] as Object),
  realizedPnL: const DecimalConverter().fromJson(json['realizedPnL'] as Object),
  unrealizedPnL: const DecimalConverter().fromJson(
    json['unrealizedPnL'] as Object,
  ),
  updatedAt: json['updatedAt'] as String,
);

Map<String, dynamic> _$MerchantPositionModelToJson(
  _MerchantPositionModel instance,
) => <String, dynamic>{
  'userId': instance.userId,
  'spiceGradeId': instance.spiceGradeId,
  'totalQty': const DecimalConverter().toJson(instance.totalQty),
  'totalCost': const DecimalConverter().toJson(instance.totalCost),
  'avgCost': const DecimalConverter().toJson(instance.avgCost),
  'todayPrice': const DecimalConverter().toJson(instance.todayPrice),
  'realizedPnL': const DecimalConverter().toJson(instance.realizedPnL),
  'unrealizedPnL': const DecimalConverter().toJson(instance.unrealizedPnL),
  'updatedAt': instance.updatedAt,
};
