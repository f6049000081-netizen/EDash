import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';

/// The app blocks screenshots and screen recording (FLAG_SECURE in MainActivity.kt), so the balance,
/// PIN pad and payments can't be captured by other apps or seen in the recent-apps view. Wrap a screen
/// people are meant to share, such as a shop's QR code, in [AllowScreenshots] to lift the block while
/// it's on screen.
class AllowScreenshots extends StatefulWidget {
  const AllowScreenshots({super.key, required this.child});
  final Widget child;

  @override
  State<AllowScreenshots> createState() => _AllowScreenshotsState();
}

class _AllowScreenshotsState extends State<AllowScreenshots> {
  static const _channel = MethodChannel('gebeya/screen');
  static int _open = 0; // nested or overlapping screens: secure again only when the last one closes

  static Future<void> _set(bool secure) async {
    try {
      await _channel.invokeMethod<void>('setSecure', {'secure': secure});
    } on MissingPluginException {
      // iOS and tests have no native side.
    } on PlatformException {
      // Leave the window as it is.
    }
  }

  @override
  void initState() {
    super.initState();
    if (_open++ == 0) _set(false);
  }

  @override
  void dispose() {
    if (--_open == 0) _set(true);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => widget.child;
}
