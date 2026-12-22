// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format width=80

// **************************************************************************
// InjectableConfigGenerator
// **************************************************************************

// ignore_for_file: type=lint
// coverage:ignore-file

// ignore_for_file: no_leading_underscores_for_library_prefixes
import 'package:dio/dio.dart' as _i361;
import 'package:get_it/get_it.dart' as _i174;
import 'package:graphql_flutter/graphql_flutter.dart' as _i128;
import 'package:hive_ce/hive.dart' as _i738;
import 'package:injectable/injectable.dart' as _i526;

import '../../features/admin/data/datasources/admin_remote_data_source.dart'
    as _i517;
import '../../features/admin/data/repositories/admin_repository_impl.dart'
    as _i335;
import '../../features/admin/domain/entities/product_entity.dart' as _i222;
import '../../features/admin/domain/repositories/admin_repository.dart'
    as _i583;
import '../../features/admin/domain/usecases/admin_usecases.dart' as _i817;
import '../../features/admin/presentation/bloc/dashboard/admin_dashboard_bloc.dart'
    as _i101;
import '../../features/admin/presentation/bloc/products/admin_products_bloc.dart'
    as _i897;
import '../../features/admin/presentation/bloc/products/product_action_bloc.dart'
    as _i1015;
import '../../features/admin/presentation/bloc/products/set_grade_price_cubit.dart'
    as _i684;
import '../../features/admin/presentation/cubit/admin_navigation_cubit.dart'
    as _i176;
import '../../features/auth/data/datasources/auth_remote_data_source.dart'
    as _i107;
import '../../features/auth/data/repositories/auth_repository_impl.dart'
    as _i153;
import '../../features/auth/domain/repositories/auth_repository.dart' as _i787;
import '../../features/auth/domain/usecases/check_email_usecase.dart' as _i879;
import '../../features/auth/domain/usecases/get_profile_usecase.dart' as _i568;
import '../../features/auth/domain/usecases/login_usecase.dart' as _i188;
import '../../features/auth/domain/usecases/logout_usecase.dart' as _i48;
import '../../features/auth/domain/usecases/register_usecase.dart' as _i941;
import '../../features/auth/presentation/bloc/login/login_bloc.dart' as _i208;
import '../../features/auth/presentation/bloc/profile/profile_bloc.dart'
    as _i228;
import '../../features/auth/presentation/bloc/register/register_bloc.dart'
    as _i210;
import '../../features/auth/presentation/cubit/check_email_cubit.dart' as _i699;
import '../../features/marketplace/data/datasources/marketplace_remote_data_source.dart'
    as _i757;
import '../../features/marketplace/data/repositories/marketplace_repository_impl.dart'
    as _i92;
import '../../features/marketplace/domain/entities/listing_entity.dart'
    as _i640;
import '../../features/marketplace/domain/repositories/marketplace_repository.dart'
    as _i633;
import '../../features/marketplace/domain/usecases/marketplace_usecases.dart'
    as _i217;
import '../../features/marketplace/presentation/cubit/create_listing_cubit.dart'
    as _i923;
import '../../features/marketplace/presentation/cubit/listing_detail_cubit.dart'
    as _i150;
import '../../features/marketplace/presentation/cubit/listings_cubit.dart'
    as _i90;
import '../../features/merchant/data/datasources/merchant_remote_data_source.dart'
    as _i542;
import '../../features/merchant/data/repositories/merchant_repository_impl.dart'
    as _i458;
import '../../features/merchant/domain/repositories/merchant_repository.dart'
    as _i90;
import '../../features/merchant/domain/usecases/get_merchant_dashboard_usecase.dart'
    as _i702;
import '../../features/merchant/domain/usecases/get_merchant_details_usecase.dart'
    as _i814;
import '../../features/merchant/domain/usecases/merchant_market_usecases.dart'
    as _i214;
import '../../features/merchant/domain/usecases/save_merchant_details_usecase.dart'
    as _i144;
import '../../features/merchant/presentation/bloc/inventory/merchant_inventory_bloc.dart'
    as _i184;
import '../../features/merchant/presentation/bloc/merchant_dashboard/merchant_dashboard_bloc.dart'
    as _i353;
import '../../features/merchant/presentation/bloc/merchant_details_bloc.dart'
    as _i1050;
import '../../features/merchant/presentation/bloc/positions/merchant_positions_bloc.dart'
    as _i909;
import '../../features/merchant/presentation/bloc/transactions/merchant_transactions_bloc.dart'
    as _i472;
import '../../features/merchant/presentation/cubit/merchant_navigation_cubit.dart'
    as _i461;
import '../../features/merchant/presentation/cubit/record_purchase_cubit.dart'
    as _i559;
import '../../features/onboarding/presentation/bloc/onboarding_cubit.dart'
    as _i153;
import '../../features/onboarding/presentation/bloc/splash_cubit.dart' as _i128;
import '../network/graphql_module.dart' as _i122;
import '../network/network_module.dart' as _i200;
import '../network/token_interceptor.dart' as _i34;
import '../storage/hive_module.dart' as _i824;
import '../storage/secure_storage.dart' as _i619;

extension GetItInjectableX on _i174.GetIt {
  // initializes the registration of main-scope dependencies inside of GetIt
  Future<_i174.GetIt> init({
    String? environment,
    _i526.EnvironmentFilter? environmentFilter,
  }) async {
    final gh = _i526.GetItHelper(this, environment, environmentFilter);
    final storageModule = _$StorageModule();
    final graphQLModule = _$GraphQLModule();
    final networkModule = _$NetworkModule();
    gh.factory<_i176.AdminNavigationCubit>(() => _i176.AdminNavigationCubit());
    gh.factory<_i461.MerchantNavigationCubit>(
      () => _i461.MerchantNavigationCubit(),
    );
    await gh.lazySingletonAsync<_i738.Box<dynamic>>(
      () => storageModule.cacheBox,
      preResolve: true,
    );
    gh.lazySingleton<_i619.EncryptedStorage>(() => _i619.EncryptedStorage());
    gh.factory<_i128.SplashCubit>(
      () => _i128.SplashCubit(
        gh<_i619.EncryptedStorage>(),
        gh<_i738.Box<dynamic>>(),
      ),
    );
    gh.factory<_i34.TokenInterceptor>(
      () => _i34.TokenInterceptor(gh<_i619.EncryptedStorage>()),
    );
    gh.lazySingleton<_i128.GraphQLClient>(
      () => graphQLModule.getGraphQLClient(gh<_i619.EncryptedStorage>()),
    );
    gh.lazySingleton<_i361.Dio>(
      () => networkModule.dio(gh<_i34.TokenInterceptor>()),
    );
    gh.lazySingleton<_i757.MarketplaceRemoteDataSource>(
      () => _i757.MarketplaceRemoteDataSourceImpl(gh<_i128.GraphQLClient>()),
    );
    gh.factory<_i153.OnboardingCubit>(
      () => _i153.OnboardingCubit(gh<_i738.Box<dynamic>>()),
    );
    gh.factory<_i517.AdminProductRemoteDataSource>(
      () => _i517.AdminProductRemoteDataSourceImpl(
        gh<_i128.GraphQLClient>(),
        gh<_i361.Dio>(),
      ),
    );
    gh.lazySingleton<_i107.AuthRemoteDataSource>(
      () => _i107.AuthRemoteDataSourceImpl(gh<_i361.Dio>()),
    );
    gh.lazySingleton<_i542.MerchantRemoteDataSource>(
      () => _i542.MerchantRemoteDataSourceImpl(
        gh<_i361.Dio>(),
        gh<_i128.GraphQLClient>(),
      ),
    );
    gh.factory<_i583.AdminProductRepository>(
      () => _i335.AdminProductRepositoryImpl(
        gh<_i517.AdminProductRemoteDataSource>(),
      ),
    );
    gh.lazySingleton<_i633.MarketplaceRepository>(
      () => _i92.MarketplaceRepositoryImpl(
        gh<_i757.MarketplaceRemoteDataSource>(),
      ),
    );
    gh.lazySingleton<_i787.AuthRepository>(
      () => _i153.AuthRepositoryImpl(
        gh<_i107.AuthRemoteDataSource>(),
        gh<_i619.EncryptedStorage>(),
      ),
    );
    gh.factory<_i217.GetListingsUseCase>(
      () => _i217.GetListingsUseCase(gh<_i633.MarketplaceRepository>()),
    );
    gh.factory<_i217.GetListingUseCase>(
      () => _i217.GetListingUseCase(gh<_i633.MarketplaceRepository>()),
    );
    gh.factory<_i217.GetSellableLotsUseCase>(
      () => _i217.GetSellableLotsUseCase(gh<_i633.MarketplaceRepository>()),
    );
    gh.factory<_i217.CreateListingUseCase>(
      () => _i217.CreateListingUseCase(gh<_i633.MarketplaceRepository>()),
    );
    gh.factory<_i217.PlaceBidUseCase>(
      () => _i217.PlaceBidUseCase(gh<_i633.MarketplaceRepository>()),
    );
    gh.factory<_i217.CloseListingUseCase>(
      () => _i217.CloseListingUseCase(gh<_i633.MarketplaceRepository>()),
    );
    gh.factory<_i217.CancelListingUseCase>(
      () => _i217.CancelListingUseCase(gh<_i633.MarketplaceRepository>()),
    );
    gh.lazySingleton<_i879.CheckEmailUseCase>(
      () => _i879.CheckEmailUseCase(gh<_i787.AuthRepository>()),
    );
    gh.lazySingleton<_i568.GetProfileUseCase>(
      () => _i568.GetProfileUseCase(gh<_i787.AuthRepository>()),
    );
    gh.lazySingleton<_i188.LoginUseCase>(
      () => _i188.LoginUseCase(gh<_i787.AuthRepository>()),
    );
    gh.lazySingleton<_i48.LogoutUseCase>(
      () => _i48.LogoutUseCase(gh<_i787.AuthRepository>()),
    );
    gh.lazySingleton<_i941.RegisterUseCase>(
      () => _i941.RegisterUseCase(gh<_i787.AuthRepository>()),
    );
    gh.lazySingleton<_i90.MerchantRepository>(
      () => _i458.MerchantRepositoryImpl(gh<_i542.MerchantRemoteDataSource>()),
    );
    gh.factory<_i817.GetAdminDashboardUseCase>(
      () => _i817.GetAdminDashboardUseCase(gh<_i583.AdminProductRepository>()),
    );
    gh.factory<_i817.GetProductsUseCase>(
      () => _i817.GetProductsUseCase(gh<_i583.AdminProductRepository>()),
    );
    gh.factory<_i817.CreateProductUseCase>(
      () => _i817.CreateProductUseCase(gh<_i583.AdminProductRepository>()),
    );
    gh.factory<_i817.CreateGradeUseCase>(
      () => _i817.CreateGradeUseCase(gh<_i583.AdminProductRepository>()),
    );
    gh.factory<_i817.CreateDailyPriceUseCase>(
      () => _i817.CreateDailyPriceUseCase(gh<_i583.AdminProductRepository>()),
    );
    gh.factory<_i817.GetProductsRestUseCase>(
      () => _i817.GetProductsRestUseCase(gh<_i583.AdminProductRepository>()),
    );
    gh.factoryParam<_i90.ListingsCubit, _i640.ListingScope, dynamic>(
      (scope, _) => _i90.ListingsCubit(gh<_i217.GetListingsUseCase>(), scope),
    );
    gh.factory<_i228.ProfileBloc>(
      () => _i228.ProfileBloc(
        gh<_i568.GetProfileUseCase>(),
        gh<_i48.LogoutUseCase>(),
        gh<_i941.RegisterUseCase>(),
      ),
    );
    gh.factoryParam<_i150.ListingDetailCubit, String, dynamic>(
      (listingId, _) => _i150.ListingDetailCubit(
        gh<_i217.GetListingUseCase>(),
        gh<_i217.PlaceBidUseCase>(),
        gh<_i217.CloseListingUseCase>(),
        gh<_i217.CancelListingUseCase>(),
        listingId,
      ),
    );
    gh.factory<_i208.LoginBloc>(
      () => _i208.LoginBloc(gh<_i188.LoginUseCase>()),
    );
    gh.factory<_i699.CheckEmailCubit>(
      () => _i699.CheckEmailCubit(gh<_i879.CheckEmailUseCase>()),
    );
    gh.factoryParam<_i684.SetGradePriceCubit, _i222.ProductEntity, dynamic>(
      (product, _) => _i684.SetGradePriceCubit(
        gh<_i817.CreateDailyPriceUseCase>(),
        product: product,
      ),
    );
    gh.lazySingleton<_i814.GetMerchantDetailsUseCase>(
      () => _i814.GetMerchantDetailsUseCase(gh<_i90.MerchantRepository>()),
    );
    gh.lazySingleton<_i144.SaveMerchantDetailsUseCase>(
      () => _i144.SaveMerchantDetailsUseCase(gh<_i90.MerchantRepository>()),
    );
    gh.factory<_i702.GetMerchantDashboardUseCase>(
      () => _i702.GetMerchantDashboardUseCase(gh<_i90.MerchantRepository>()),
    );
    gh.factory<_i702.GetMerchantPnlTrendUseCase>(
      () => _i702.GetMerchantPnlTrendUseCase(gh<_i90.MerchantRepository>()),
    );
    gh.factory<_i702.GetMerchantActivityTrendUseCase>(
      () =>
          _i702.GetMerchantActivityTrendUseCase(gh<_i90.MerchantRepository>()),
    );
    gh.factory<_i214.GetMerchantProductsUseCase>(
      () => _i214.GetMerchantProductsUseCase(gh<_i90.MerchantRepository>()),
    );
    gh.factory<_i214.GetMerchantPositionsUseCase>(
      () => _i214.GetMerchantPositionsUseCase(gh<_i90.MerchantRepository>()),
    );
    gh.factory<_i214.RecordPurchaseUseCase>(
      () => _i214.RecordPurchaseUseCase(gh<_i90.MerchantRepository>()),
    );
    gh.factory<_i214.GetMerchantGradePositionUseCase>(
      () =>
          _i214.GetMerchantGradePositionUseCase(gh<_i90.MerchantRepository>()),
    );
    gh.factory<_i214.ListMerchantTransactionsUseCase>(
      () =>
          _i214.ListMerchantTransactionsUseCase(gh<_i90.MerchantRepository>()),
    );
    gh.factory<_i214.ListMerchantGradeTransactionsUseCase>(
      () => _i214.ListMerchantGradeTransactionsUseCase(
        gh<_i90.MerchantRepository>(),
      ),
    );
    gh.factory<_i210.RegisterBloc>(
      () => _i210.RegisterBloc(gh<_i941.RegisterUseCase>()),
    );
    gh.factory<_i559.RecordPurchaseCubit>(
      () => _i559.RecordPurchaseCubit(
        gh<_i214.GetMerchantProductsUseCase>(),
        gh<_i214.RecordPurchaseUseCase>(),
      ),
    );
    gh.factory<_i909.MerchantPositionsBloc>(
      () =>
          _i909.MerchantPositionsBloc(gh<_i214.GetMerchantPositionsUseCase>()),
    );
    gh.factory<_i897.AdminProductsBloc>(
      () => _i897.AdminProductsBloc(gh<_i817.GetProductsUseCase>()),
    );
    gh.factory<_i1015.ProductActionBloc>(
      () => _i1015.ProductActionBloc(
        gh<_i817.CreateProductUseCase>(),
        gh<_i817.CreateGradeUseCase>(),
        gh<_i817.GetProductsRestUseCase>(),
      ),
    );
    gh.factory<_i1050.MerchantDetailsBloc>(
      () => _i1050.MerchantDetailsBloc(
        gh<_i814.GetMerchantDetailsUseCase>(),
        gh<_i144.SaveMerchantDetailsUseCase>(),
      ),
    );
    gh.factory<_i472.MerchantTransactionsBloc>(
      () => _i472.MerchantTransactionsBloc(
        gh<_i214.GetMerchantProductsUseCase>(),
        gh<_i214.ListMerchantTransactionsUseCase>(),
        gh<_i214.ListMerchantGradeTransactionsUseCase>(),
      ),
    );
    gh.factory<_i101.AdminDashboardBloc>(
      () => _i101.AdminDashboardBloc(gh<_i817.GetAdminDashboardUseCase>()),
    );
    gh.factory<_i923.CreateListingCubit>(
      () => _i923.CreateListingCubit(
        gh<_i214.GetMerchantProductsUseCase>(),
        gh<_i214.GetMerchantPositionsUseCase>(),
        gh<_i217.GetSellableLotsUseCase>(),
        gh<_i217.CreateListingUseCase>(),
      ),
    );
    gh.factory<_i353.MerchantDashboardBloc>(
      () => _i353.MerchantDashboardBloc(
        gh<_i702.GetMerchantDashboardUseCase>(),
        gh<_i214.ListMerchantTransactionsUseCase>(),
      ),
    );
    gh.factory<_i184.MerchantInventoryBloc>(
      () => _i184.MerchantInventoryBloc(
        gh<_i214.GetMerchantProductsUseCase>(),
        gh<_i214.GetMerchantPositionsUseCase>(),
      ),
    );
    return this;
  }
}

class _$StorageModule extends _i824.StorageModule {}

class _$GraphQLModule extends _i122.GraphQLModule {}

class _$NetworkModule extends _i200.NetworkModule {}
