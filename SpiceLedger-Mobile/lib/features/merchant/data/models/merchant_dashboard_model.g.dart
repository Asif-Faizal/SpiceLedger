// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'merchant_dashboard_model.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

_MerchantDashboardSummaryModel _$MerchantDashboardSummaryModelFromJson(
  Map<String, dynamic> json,
) => _MerchantDashboardSummaryModel(
  portfolioValue: const DecimalConverter().fromJson(
    json['portfolioValue'] as Object,
  ),
  totalCost: const DecimalConverter().fromJson(json['totalCost'] as Object),
  totalRealizedPnL: const DecimalConverter().fromJson(
    json['totalRealizedPnL'] as Object,
  ),
  totalUnrealizedPnL: const DecimalConverter().fromJson(
    json['totalUnrealizedPnL'] as Object,
  ),
  netPnL: const DecimalConverter().fromJson(json['netPnL'] as Object),
  openPositions: (json['openPositions'] as num).toInt(),
  totalQuantityKg: const DecimalConverter().fromJson(
    json['totalQuantityKg'] as Object,
  ),
  tradesInPeriod: (json['tradesInPeriod'] as num).toInt(),
  buyVolumeInPeriod: const DecimalConverter().fromJson(
    json['buyVolumeInPeriod'] as Object,
  ),
  sellVolumeInPeriod: const DecimalConverter().fromJson(
    json['sellVolumeInPeriod'] as Object,
  ),
);

Map<String, dynamic> _$MerchantDashboardSummaryModelToJson(
  _MerchantDashboardSummaryModel instance,
) => <String, dynamic>{
  'portfolioValue': const DecimalConverter().toJson(instance.portfolioValue),
  'totalCost': const DecimalConverter().toJson(instance.totalCost),
  'totalRealizedPnL': const DecimalConverter().toJson(
    instance.totalRealizedPnL,
  ),
  'totalUnrealizedPnL': const DecimalConverter().toJson(
    instance.totalUnrealizedPnL,
  ),
  'netPnL': const DecimalConverter().toJson(instance.netPnL),
  'openPositions': instance.openPositions,
  'totalQuantityKg': const DecimalConverter().toJson(instance.totalQuantityKg),
  'tradesInPeriod': instance.tradesInPeriod,
  'buyVolumeInPeriod': const DecimalConverter().toJson(
    instance.buyVolumeInPeriod,
  ),
  'sellVolumeInPeriod': const DecimalConverter().toJson(
    instance.sellVolumeInPeriod,
  ),
};

_MerchantHoldingModel _$MerchantHoldingModelFromJson(
  Map<String, dynamic> json,
) => _MerchantHoldingModel(
  spiceGradeId: json['spiceGradeId'] as String,
  productName: json['productName'] as String,
  gradeName: json['gradeName'] as String,
  quantity: const DecimalConverter().fromJson(json['quantity'] as Object),
  avgCost: const DecimalConverter().fromJson(json['avgCost'] as Object),
  todayPrice: const DecimalConverter().fromJson(json['todayPrice'] as Object),
  marketValue: const DecimalConverter().fromJson(json['marketValue'] as Object),
  costBasis: const DecimalConverter().fromJson(json['costBasis'] as Object),
  unrealizedPnL: const DecimalConverter().fromJson(
    json['unrealizedPnL'] as Object,
  ),
  unrealizedPnLPercent: const DecimalConverter().fromJson(
    json['unrealizedPnLPercent'] as Object,
  ),
  realizedPnL: const DecimalConverter().fromJson(json['realizedPnL'] as Object),
  weightPercent: const DecimalConverter().fromJson(
    json['weightPercent'] as Object,
  ),
);

Map<String, dynamic> _$MerchantHoldingModelToJson(
  _MerchantHoldingModel instance,
) => <String, dynamic>{
  'spiceGradeId': instance.spiceGradeId,
  'productName': instance.productName,
  'gradeName': instance.gradeName,
  'quantity': const DecimalConverter().toJson(instance.quantity),
  'avgCost': const DecimalConverter().toJson(instance.avgCost),
  'todayPrice': const DecimalConverter().toJson(instance.todayPrice),
  'marketValue': const DecimalConverter().toJson(instance.marketValue),
  'costBasis': const DecimalConverter().toJson(instance.costBasis),
  'unrealizedPnL': const DecimalConverter().toJson(instance.unrealizedPnL),
  'unrealizedPnLPercent': const DecimalConverter().toJson(
    instance.unrealizedPnLPercent,
  ),
  'realizedPnL': const DecimalConverter().toJson(instance.realizedPnL),
  'weightPercent': const DecimalConverter().toJson(instance.weightPercent),
};

_PortfolioMixItemModel _$PortfolioMixItemModelFromJson(
  Map<String, dynamic> json,
) => _PortfolioMixItemModel(
  label: json['label'] as String,
  value: const DecimalConverter().fromJson(json['value'] as Object),
  quantity: const DecimalConverter().fromJson(json['quantity'] as Object),
);

Map<String, dynamic> _$PortfolioMixItemModelToJson(
  _PortfolioMixItemModel instance,
) => <String, dynamic>{
  'label': instance.label,
  'value': const DecimalConverter().toJson(instance.value),
  'quantity': const DecimalConverter().toJson(instance.quantity),
};

_PnlTrendPointModel _$PnlTrendPointModelFromJson(Map<String, dynamic> json) =>
    _PnlTrendPointModel(
      date: json['date'] as String,
      dailyRealizedPnL: const DecimalConverter().fromJson(
        json['dailyRealizedPnL'] as Object,
      ),
      cumulativeRealizedPnL: const DecimalConverter().fromJson(
        json['cumulativeRealizedPnL'] as Object,
      ),
    );

Map<String, dynamic> _$PnlTrendPointModelToJson(_PnlTrendPointModel instance) =>
    <String, dynamic>{
      'date': instance.date,
      'dailyRealizedPnL': const DecimalConverter().toJson(
        instance.dailyRealizedPnL,
      ),
      'cumulativeRealizedPnL': const DecimalConverter().toJson(
        instance.cumulativeRealizedPnL,
      ),
    };

_ActivityTrendPointModel _$ActivityTrendPointModelFromJson(
  Map<String, dynamic> json,
) => _ActivityTrendPointModel(
  date: json['date'] as String,
  buyQuantity: const DecimalConverter().fromJson(json['buyQuantity'] as Object),
  sellQuantity: const DecimalConverter().fromJson(
    json['sellQuantity'] as Object,
  ),
  buyCount: (json['buyCount'] as num).toInt(),
  sellCount: (json['sellCount'] as num).toInt(),
);

Map<String, dynamic> _$ActivityTrendPointModelToJson(
  _ActivityTrendPointModel instance,
) => <String, dynamic>{
  'date': instance.date,
  'buyQuantity': const DecimalConverter().toJson(instance.buyQuantity),
  'sellQuantity': const DecimalConverter().toJson(instance.sellQuantity),
  'buyCount': instance.buyCount,
  'sellCount': instance.sellCount,
};

_MerchantTransactionModel _$MerchantTransactionModelFromJson(
  Map<String, dynamic> json,
) => _MerchantTransactionModel(
  id: json['id'] as String,
  userId: json['userId'] as String,
  spiceGradeId: json['spiceGradeId'] as String,
  type: json['type'] as String,
  quantity: const DecimalConverter().fromJson(json['quantity'] as Object),
  price: const DecimalConverter().fromJson(json['price'] as Object),
  tradeDate: json['tradeDate'] as String,
  createdAt: json['createdAt'] as String,
);

Map<String, dynamic> _$MerchantTransactionModelToJson(
  _MerchantTransactionModel instance,
) => <String, dynamic>{
  'id': instance.id,
  'userId': instance.userId,
  'spiceGradeId': instance.spiceGradeId,
  'type': instance.type,
  'quantity': const DecimalConverter().toJson(instance.quantity),
  'price': const DecimalConverter().toJson(instance.price),
  'tradeDate': instance.tradeDate,
  'createdAt': instance.createdAt,
};

_MerchantInsightModel _$MerchantInsightModelFromJson(
  Map<String, dynamic> json,
) => _MerchantInsightModel(
  kind: json['kind'] as String,
  title: json['title'] as String,
  body: json['body'] as String,
  spiceGradeId: json['spiceGradeId'] as String?,
  severity: json['severity'] as String,
);

Map<String, dynamic> _$MerchantInsightModelToJson(
  _MerchantInsightModel instance,
) => <String, dynamic>{
  'kind': instance.kind,
  'title': instance.title,
  'body': instance.body,
  'spiceGradeId': instance.spiceGradeId,
  'severity': instance.severity,
};

_MerchantMoverModel _$MerchantMoverModelFromJson(Map<String, dynamic> json) =>
    _MerchantMoverModel(
      spiceGradeId: json['spiceGradeId'] as String,
      productName: json['productName'] as String,
      gradeName: json['gradeName'] as String,
      todayPrice: const DecimalConverter().fromJson(
        json['todayPrice'] as Object,
      ),
      previousPrice: const DecimalConverter().fromJson(
        json['previousPrice'] as Object,
      ),
      changePercent: const DecimalConverter().fromJson(
        json['changePercent'] as Object,
      ),
      direction: json['direction'] as String,
    );

Map<String, dynamic> _$MerchantMoverModelToJson(_MerchantMoverModel instance) =>
    <String, dynamic>{
      'spiceGradeId': instance.spiceGradeId,
      'productName': instance.productName,
      'gradeName': instance.gradeName,
      'todayPrice': const DecimalConverter().toJson(instance.todayPrice),
      'previousPrice': const DecimalConverter().toJson(instance.previousPrice),
      'changePercent': const DecimalConverter().toJson(instance.changePercent),
      'direction': instance.direction,
    };

_MerchantDashboardModel _$MerchantDashboardModelFromJson(
  Map<String, dynamic> json,
) => _MerchantDashboardModel(
  summary: MerchantDashboardSummaryModel.fromJson(
    json['summary'] as Map<String, dynamic>,
  ),
  holdings: (json['holdings'] as List<dynamic>)
      .map((e) => MerchantHoldingModel.fromJson(e as Map<String, dynamic>))
      .toList(),
  portfolioMix: json['portfolioMix'] == null
      ? const []
      : _portfolioMixFromJson(json['portfolioMix']),
  pnlTrend: (json['pnlTrend'] as List<dynamic>)
      .map((e) => PnlTrendPointModel.fromJson(e as Map<String, dynamic>))
      .toList(),
  activityTrend: (json['activityTrend'] as List<dynamic>)
      .map((e) => ActivityTrendPointModel.fromJson(e as Map<String, dynamic>))
      .toList(),
  recentTransactions: (json['recentTransactions'] as List<dynamic>)
      .map((e) => MerchantTransactionModel.fromJson(e as Map<String, dynamic>))
      .toList(),
  insights: (json['insights'] as List<dynamic>)
      .map((e) => MerchantInsightModel.fromJson(e as Map<String, dynamic>))
      .toList(),
  movers: (json['movers'] as List<dynamic>)
      .map((e) => MerchantMoverModel.fromJson(e as Map<String, dynamic>))
      .toList(),
);

Map<String, dynamic> _$MerchantDashboardModelToJson(
  _MerchantDashboardModel instance,
) => <String, dynamic>{
  'summary': instance.summary,
  'holdings': instance.holdings,
  'portfolioMix': instance.portfolioMix,
  'pnlTrend': instance.pnlTrend,
  'activityTrend': instance.activityTrend,
  'recentTransactions': instance.recentTransactions,
  'insights': instance.insights,
  'movers': instance.movers,
};
