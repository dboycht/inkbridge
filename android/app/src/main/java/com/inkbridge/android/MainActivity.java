package com.inkbridge.android;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.SharedPreferences;
import android.graphics.Color;
import android.graphics.Insets;
import android.os.Build;
import android.os.Bundle;
import android.text.InputType;
import android.view.Gravity;
import android.view.View;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.WindowManager;
import android.view.inputmethod.EditorInfo;
import android.view.inputmethod.InputMethodManager;
import android.widget.ArrayAdapter;
import android.widget.Button;
import android.widget.CheckBox;
import android.widget.EditText;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.Spinner;
import android.widget.TextView;

import java.util.concurrent.atomic.AtomicReference;

public final class MainActivity extends Activity implements ProjectionView.Listener {
    private static final int[] FPS_OPTIONS = {30, 45, RemoteSession.HOST_FPS};
    private static final int[] SCALE_OPTIONS = {1, 2, 3, 4};
    private static final int DEFAULT_SCALE = 2;

    private SharedPreferences prefs;
    private LinearLayout root;
    private LinearLayout header;
    private ProjectionView projection;
    private ScrollView connectionForm;
    private EditText address;
    private TextView status;
    private TextView overlay;
    private TextView settingsDetails;
    private Button connect;
    private AlertDialog settings;
    private RemoteSession session;
    private RemoteSession.Stats stats = RemoteSession.Stats.EMPTY;
    private boolean projecting;
    private boolean immersive;
    private int generation;
    private int effectiveLimit;

    private record VideoUpdate(RemoteSession.Frame frame, RemoteSession.Stats stats) {}

    @Override
    public void onCreate(Bundle state) {
        super.onCreate(state);
        prefs = getSharedPreferences("projection", MODE_PRIVATE);
        if (Build.VERSION.SDK_INT >= 30) getWindow().setDecorFitsSystemWindows(false);

        root = column(0);
        root.setBackgroundColor(0xff101113);
        root.setOnApplyWindowInsetsListener(this::applyInsets);
        setContentView(root);

        header = new LinearLayout(this);
        header.setGravity(Gravity.CENTER_VERTICAL);
        header.setPadding(dp(12), 0, dp(4), 0);
        TextView title = text(R.string.app_name);
        title.setTextSize(18);
        header.addView(title);
        status = text(R.string.disconnected);
        status.setGravity(Gravity.END);
        status.setPadding(dp(8), 0, dp(8), 0);
        header.addView(status, new LinearLayout.LayoutParams(0, -2, 1));
        connect = button(R.string.connect, () -> {
            if (session == null) connect();
            else disconnect(R.string.disconnected);
        });
        header.addView(connect);
        root.addView(header, new LinearLayout.LayoutParams(-1, -2));

        FrameLayout content = new FrameLayout(this);
        root.addView(content, new LinearLayout.LayoutParams(-1, 0, 1));
        projection = new ProjectionView(this, this);
        projection.setScale(prefs.getInt("scale", DEFAULT_SCALE));
        content.addView(projection, new FrameLayout.LayoutParams(-1, -1));
        projection.setVisibility(View.GONE);

        overlay = text(0);
        overlay.setTextIsSelectable(false);
        overlay.setTextColor(Color.WHITE);
        overlay.setPadding(dp(8), dp(6), dp(8), dp(6));
        overlay.setBackgroundColor(0xcc202124);
        FrameLayout.LayoutParams overlayLayout = new FrameLayout.LayoutParams(-2, -2, Gravity.TOP | Gravity.START);
        overlayLayout.setMargins(dp(8), dp(8), dp(8), dp(8));
        content.addView(overlay, overlayLayout);
        overlay.setVisibility(View.GONE);

        connectionForm = new ScrollView(this);
        connectionForm.setFillViewport(true);
        LinearLayout form = column(20);
        form.setGravity(Gravity.CENTER_VERTICAL);
        TextView instructions = text(R.string.connection_hint);
        instructions.setTextSize(16);
        form.addView(instructions);
        address = new EditText(this);
        address.setSingleLine(true);
        address.setHint(R.string.address_hint);
        address.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_URI);
        address.setImeOptions(EditorInfo.IME_ACTION_GO | EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING);
        address.setOnEditorActionListener((field, action, event) -> {
            if (action != EditorInfo.IME_ACTION_GO || session != null) return false;
            connect();
            return true;
        });
        address.setSaveEnabled(false);
        address.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO);
        form.addView(address, new LinearLayout.LayoutParams(-1, -2));
        form.addView(button(R.string.settings, this::onOpenSettings));
        connectionForm.addView(form, new ScrollView.LayoutParams(-1, -2));
        content.addView(connectionForm, new FrameLayout.LayoutParams(-1, -1));
    }

    private void connect() {
        RemoteSession.Address target;
        try {
            target = RemoteSession.Address.parse(address.getText().toString());
        } catch (IllegalArgumentException e) {
            address.setError(getString(R.string.invalid_address));
            return;
        }
        int id = ++generation;
        session = new RemoteSession(target, configuredFps(),
            new RemoteSession.Listener() {
                private final AtomicReference<VideoUpdate> pending = new AtomicReference<>();

                @Override
                public void onDesktop(int width, int height) {
                    runOnUiThread(() -> {
                        if (id != generation) return;
                        connectionForm.setVisibility(View.GONE);
                        header.setVisibility(View.GONE);
                        projection.setVisibility(View.VISIBLE);
                        projection.setDesktop(width, height);
                        setProjectionFullscreen(true);
                    });
                }

                @Override
                public void onFrame(RemoteSession.Frame frame, RemoteSession.Stats metrics) {
                    VideoUpdate previous = pending.getAndSet(new VideoUpdate(frame, metrics));
                    if (previous == null) runOnUiThread(() -> {
                        VideoUpdate update = pending.getAndSet(null);
                        if (id == generation) display(update.frame(), update.stats());
                    });
                }

                @Override
                public void onFailure(int message) {
                    runOnUiThread(() -> {
                        if (id == generation) disconnect(message);
                    });
                }
            });
        address.clearFocus();
        getSystemService(InputMethodManager.class).hideSoftInputFromWindow(address.getWindowToken(), 0);
        status.setText(R.string.connecting);
        connect.setText(R.string.disconnect);
        session.start();
    }

    private void display(RemoteSession.Frame frame, RemoteSession.Stats metrics) {
        boolean started = !projecting;
        if (started) {
            projecting = true;
            status.setText(R.string.projecting);
            connect.setText(R.string.disconnect);
            getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        }
        projection.setFrame(frame);
        if (started || stats != metrics || effectiveLimit != frame.limit()) {
            stats = metrics;
            effectiveLimit = frame.limit();
            updateMetrics();
        }
    }

    private void disconnect(int message) {
        generation++;
        if (session != null) session.close();
        session = null;
        projecting = false;
        stats = RemoteSession.Stats.EMPTY;
        effectiveLimit = 0;
        projection.cancelGesture();
        projection.setDesktop(0, 0);
        projection.setVisibility(View.GONE);
        header.setVisibility(View.VISIBLE);
        connectionForm.setVisibility(View.VISIBLE);
        setProjectionFullscreen(false);
        overlay.setVisibility(View.GONE);
        status.setText(message);
        connect.setText(R.string.connect);
        getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        updateMetrics();
    }

    @Override
    protected void onPause() {
        super.onPause();
        if (session != null) disconnect(R.string.disconnected);
    }

    @Override
    public void onInput(String kind, float x, float y) {
        if (session != null && settings == null) session.input(kind, x, y);
    }

    @Override
    public void onViewport(RemoteSession.Viewport viewport) {
        if (session != null) session.setViewport(viewport);
    }

    private int configuredFps() {
        int saved = prefs.getInt("fps", RemoteSession.HOST_FPS);
        return saved == 30 || saved == 45 ? saved : RemoteSession.HOST_FPS;
    }

    @Override
    public void onOpenSettings() {
        if (settings != null) return;
        projection.cancelGesture();
        LinearLayout form = column(20);
        settingsDetails = text(0);
        form.addView(settingsDetails);

        Spinner scale = picker(form, R.string.display_scale, SCALE_OPTIONS, R.string.scale_value,
            prefs.getInt("scale", DEFAULT_SCALE));
        Spinner fps = picker(form, R.string.fps_limit, FPS_OPTIONS, R.string.fps_value,
            configuredFps());
        CheckBox showFps = toggle(form, R.string.show_fps, prefs.getBoolean("showFps", false));
        CheckBox diagnostics = toggle(form, R.string.show_diagnostics, prefs.getBoolean("diagnostics", false));
        form.addView(button(R.string.about, this::showAbout));
        form.addView(button(R.string.restore_defaults, () -> {
            scale.setSelection(1);
            fps.setSelection(FPS_OPTIONS.length - 1);
            showFps.setChecked(false);
            diagnostics.setChecked(false);
        }));

        ScrollView scroll = new ScrollView(this);
        scroll.addView(form);
        AlertDialog.Builder dialog = new AlertDialog.Builder(this)
            .setTitle(R.string.settings)
            .setView(scroll)
            .setPositiveButton(R.string.done, null);
        if (immersive) dialog.setNeutralButton(R.string.disconnect, (window, which) -> disconnect(R.string.disconnected));
        settings = dialog.create();
        settings.setOnDismissListener(window -> {
            int selectedScale = SCALE_OPTIONS[scale.getSelectedItemPosition()];
            int selectedFps = FPS_OPTIONS[fps.getSelectedItemPosition()];
            prefs.edit().putInt("scale", selectedScale).putInt("fps", selectedFps)
                .putBoolean("showFps", showFps.isChecked()).putBoolean("diagnostics", diagnostics.isChecked()).apply();
            projection.setScale(selectedScale);
            if (session != null) session.setFps(selectedFps);
            settings = null;
            settingsDetails = null;
            updateMetrics();
        });
        updateMetrics();
        settings.show();
    }

    private void updateMetrics() {
        String area = projection.visibleArea();
        if (settingsDetails != null) {
            settingsDetails.setText(projecting
                ? getString(R.string.connection_details, area,
                    effectiveLimit, stats.mib())
                : getString(R.string.connection_idle));
        }
        boolean showFps = prefs.getBoolean("showFps", false);
        boolean diagnostics = prefs.getBoolean("diagnostics", false);
        if (!projecting || (!showFps && !diagnostics)) {
            overlay.setVisibility(View.GONE);
            return;
        }
        String decoded = showFps ? getString(R.string.decoded, stats.fps()) : "";
        String debug = diagnostics ? getString(R.string.diagnostics, stats.receivedFps(), stats.mib(),
            stats.decodeMs(), stats.skipped(), area) : "";
        overlay.setText(showFps && diagnostics ? decoded + "\n" + debug : decoded + debug);
        overlay.setVisibility(View.VISIBLE);
    }

    @SuppressWarnings("deprecation")
    private void showAbout() {
        try {
            var info = getPackageManager().getPackageInfo(getPackageName(), 0);
            long build = Build.VERSION.SDK_INT >= 28 ? info.getLongVersionCode() : info.versionCode;
            new AlertDialog.Builder(this)
                .setTitle(R.string.about)
                .setMessage(getString(R.string.about_content, info.versionName, build))
                .setPositiveButton(R.string.done, null).show();
        } catch (android.content.pm.PackageManager.NameNotFoundException e) {
            throw new IllegalStateException(e);
        }
    }

    @SuppressWarnings("deprecation")
    private WindowInsets applyInsets(View view, WindowInsets insets) {
        if (immersive) {
            view.setPadding(0, 0, 0, 0);
            return insets;
        }
        if (Build.VERSION.SDK_INT >= 30) {
            Insets padding = insets.getInsets(WindowInsets.Type.systemBars()
                | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
            view.setPadding(padding.left, padding.top, padding.right, padding.bottom);
        } else {
            view.setPadding(insets.getSystemWindowInsetLeft(), insets.getSystemWindowInsetTop(),
                insets.getSystemWindowInsetRight(), insets.getSystemWindowInsetBottom());
        }
        return insets;
    }

    @Override
    public void onWindowFocusChanged(boolean focused) {
        super.onWindowFocusChanged(focused);
        if (focused && immersive) setProjectionFullscreen(true);
    }

    @SuppressWarnings("deprecation")
    private void setProjectionFullscreen(boolean enabled) {
        immersive = enabled;
        if (Build.VERSION.SDK_INT >= 28) {
            WindowManager.LayoutParams attributes = getWindow().getAttributes();
            attributes.layoutInDisplayCutoutMode = enabled && Build.VERSION.SDK_INT >= 30
                ? WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_ALWAYS
                : enabled ? WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES
                : WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_DEFAULT;
            getWindow().setAttributes(attributes);
        }
        if (Build.VERSION.SDK_INT >= 30) {
            WindowInsetsController controller = getWindow().getInsetsController();
            if (controller != null) {
                if (enabled) {
                    controller.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
                    controller.hide(WindowInsets.Type.systemBars());
                } else {
                    controller.show(WindowInsets.Type.systemBars());
                }
            }
        } else {
            getWindow().getDecorView().setSystemUiVisibility(enabled
                ? View.SYSTEM_UI_FLAG_LAYOUT_STABLE | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN
                    | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION | View.SYSTEM_UI_FLAG_FULLSCREEN
                    | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION | View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY : 0);
        }
        if (enabled) root.setPadding(0, 0, 0, 0);
        root.requestApplyInsets();
    }

    private LinearLayout column(int padding) {
        LinearLayout view = new LinearLayout(this);
        view.setOrientation(LinearLayout.VERTICAL);
        int inset = dp(padding);
        view.setPadding(inset, inset, inset, inset);
        return view;
    }

    private int dp(int value) {
        return Math.round(getResources().getDisplayMetrics().density * value);
    }

    private TextView text(int label) {
        TextView view = new TextView(this);
        if (label != 0) view.setText(label);
        return view;
    }

    private Button button(int label, Runnable action) {
        Button view = new Button(this);
        view.setText(label);
        view.setOnClickListener(v -> action.run());
        return view;
    }

    private CheckBox toggle(LinearLayout form, int label, boolean checked) {
        CheckBox view = new CheckBox(this);
        view.setText(label);
        view.setChecked(checked);
        form.addView(view);
        return view;
    }

    private Spinner picker(LinearLayout form, int label, int[] values, int format, int selected) {
        TextView caption = text(label);
        form.addView(caption);
        Spinner view = new Spinner(this);
        view.setId(View.generateViewId());
        caption.setLabelFor(view.getId());
        String[] labels = new String[values.length];
        int selectedIndex = 0;
        for (int i = 0; i < labels.length; i++) {
            labels[i] = getString(format, values[i]);
            if (values[i] == selected) selectedIndex = i;
        }
        ArrayAdapter<String> adapter = new ArrayAdapter<>(this, android.R.layout.simple_spinner_item, labels);
        adapter.setDropDownViewResource(android.R.layout.simple_spinner_dropdown_item);
        view.setAdapter(adapter);
        view.setSelection(selectedIndex);
        form.addView(view, new LinearLayout.LayoutParams(-1, -2));
        return view;
    }
}
