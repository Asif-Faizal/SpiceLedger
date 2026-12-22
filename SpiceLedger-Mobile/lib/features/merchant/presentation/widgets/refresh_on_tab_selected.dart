import 'package:flutter/widgets.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import '../cubit/merchant_navigation_cubit.dart';

/// The tabs stay alive in the background, but a marketplace deal can change
/// stock and transactions at any time, so each tab reloads when it is opened.
class RefreshOnTabSelected extends StatelessWidget {
  final int index;
  final VoidCallback onSelected;
  final Widget child;

  const RefreshOnTabSelected({
    super.key,
    required this.index,
    required this.onSelected,
    required this.child,
  });

  @override
  Widget build(BuildContext context) {
    return BlocListener<MerchantNavigationCubit, int>(
      listener: (_, selected) {
        if (selected == index) onSelected();
      },
      child: child,
    );
  }
}
