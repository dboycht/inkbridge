package com.inkbridge.android

import android.content.Intent
import android.content.IntentFilter
import android.content.SharedPreferences
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import android.view.WindowManager
import androidx.activity.ComponentActivity
import androidx.activity.compose.PredictiveBackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.core.content.ContextCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import java.util.concurrent.atomic.AtomicReference

class MainActivity : ComponentActivity() {
    private lateinit var preferences: SharedPreferences
    private lateinit var projection: ProjectionView
    private var relaxedCutoutMode = 0
    private var session: RemoteSession? = null
    private var generation = 0
    private var projectionArea = "\u2014"

    private var status by mutableIntStateOf(R.string.disconnected)
    private var page by mutableStateOf(WorkspacePage.Connection)
    private var settings by mutableStateOf(ProjectionPreferences())
    private var sheetOpen by mutableStateOf(false)
    private var fullScreen by mutableStateOf(false)
    private var diagnostics by mutableStateOf<ProjectionDiagnostics?>(null)
    private var backProgress by mutableFloatStateOf(0f)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        if (Build.VERSION.SDK_INT >= 28) relaxedCutoutMode = window.attributes.layoutInDisplayCutoutMode
        preferences = getSharedPreferences("projection", MODE_PRIVATE)
        val savedFps = preferences.getInt("fps", RemoteSession.HOST_FPS)
        settings = ProjectionPreferences(
            scale = preferences.getInt("scale", 2).coerceIn(1, 4),
            fps = if (savedFps in listOf(30, 45, 60)) savedFps else RemoteSession.HOST_FPS,
            showFps = preferences.getBoolean("showFps", false),
            showDiagnostics = preferences.getBoolean("diagnostics", false),
        )
        projection = ProjectionView(this, object : ProjectionView.Listener {
            override fun onInput(kind: String, x: Float, y: Float) {
                if (!sheetOpen) session?.input(kind, x, y)
            }

            override fun onViewport(viewport: RemoteSession.Viewport) {
                projectionArea = projection.visibleArea()
                session?.setViewport(viewport)
            }

            override fun onOpenSettings() {
                openProjectionSettings()
            }
        }).apply { setScale(settings.scale) }

        setContent {
            InkBridgeTheme {
                PredictiveBackHandler(enabled = !sheetOpen && (fullScreen || page != WorkspacePage.Connection)) { events ->
                    try {
                        events.collect { backProgress = it.progress }
                        if (fullScreen) disconnect() else page = WorkspacePage.Connection
                    } finally {
                        backProgress = 0f
                    }
                }
                if (fullScreen) {
                    ProjectionScreen(
                        projection = projection,
                        preferences = settings,
                        diagnostics = diagnostics,
                        backProgress = backProgress,
                    )
                    if (sheetOpen) {
                        ProjectionSettingsSheet(
                            preferences = settings,
                            diagnostics = diagnostics,
                            onChange = ::savePreferences,
                            onDismiss = { sheetOpen = false },
                            onDisconnect = { disconnect() },
                        )
                    }
                } else {
                    InkBridgeWorkspace(
                        page = page,
                        backProgress = backProgress,
                        onPage = { page = it },
                        status = status,
                        onConnect = ::toggleConnection,
                        preferences = settings,
                        onChange = ::savePreferences,
                    )
                }
            }
        }
        if (savedInstanceState == null) autoConnect(intent)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        autoConnect(intent)
    }

    // Windows starts the share with this extra after adb reverse is ready.
    private fun autoConnect(intent: Intent) {
        if (intent.getBooleanExtra("autoconnect", false) && session == null) connect()
    }

    private fun toggleConnection() {
        if (session != null) disconnect() else connect()
    }

    private fun connect() {
        status = R.string.connecting
        val id = ++generation
        session = RemoteSession(settings.fps, object : RemoteSession.Listener {
            private val pending = AtomicReference<VideoUpdate>()

            override fun onDesktop(width: Int, height: Int) {
                runOnUiThread {
                    if (id != generation) return@runOnUiThread
                    projection.setDesktop(width, height)
                    fullScreen = true
                    applyProjectionBars()
                }
            }

            override fun onFrame(frame: RemoteSession.Frame, stats: RemoteSession.Stats) {
                val previous = pending.getAndSet(VideoUpdate(frame, stats))
                if (previous == null) runOnUiThread {
                    val update = pending.getAndSet(null)
                    if (id == generation) display(update)
                }
            }

            override fun onFailure(message: Int) {
                runOnUiThread {
                    if (id == generation) disconnect(message)
                }
            }

            override fun onNotSharing() {
                runOnUiThread {
                    if (id == generation) disconnect(usbGuidance())
                }
            }
        }).also { it.start() }
    }

    // Windows opens the USB tunnel only while it shares. The sticky USB state
    // broadcast tells a computer from a charger; USB debugging is a global setting.
    private fun usbGuidance(): Int {
        val state = ContextCompat.registerReceiver(this, null,
            IntentFilter("android.hardware.usb.action.USB_STATE"), ContextCompat.RECEIVER_EXPORTED)
        val toComputer = state != null && state.getBooleanExtra("connected", false) &&
            state.getBooleanExtra("configured", false)
        val debugging = runCatching {
            Settings.Global.getInt(contentResolver, Settings.Global.ADB_ENABLED, 0)
        }.getOrDefault(0) == 1
        return when {
            !toComputer -> R.string.usb_not_connected
            !debugging -> R.string.usb_no_debugging
            else -> R.string.waiting_for_windows
        }
    }

    private fun display(update: VideoUpdate) {
        if (diagnostics == null) window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        projection.setFrame(update.frame)
        val previous = diagnostics
        if (previous == null || previous.stats !== update.stats || previous.limit != update.frame.limit()
            || previous.area != projectionArea
        ) {
            diagnostics = ProjectionDiagnostics(projectionArea, update.frame.limit(), update.stats)
        }
    }

    private fun disconnect(message: Int = R.string.disconnected) {
        generation++
        session?.close()
        session = null
        diagnostics = null
        projectionArea = "\u2014"
        projection.cancelGesture()
        projection.setDesktop(0, 0)
        sheetOpen = false
        fullScreen = false
        status = message
        page = WorkspacePage.Connection
        window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        applyProjectionBars()
    }

    override fun onPause() {
        super.onPause()
        if (session != null) disconnect()
    }

    private fun openProjectionSettings() {
        if (!fullScreen || sheetOpen) return
        projection.cancelGesture()
        sheetOpen = true
    }

    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (hasFocus && fullScreen) applyProjectionBars()
    }

    private fun savePreferences(value: ProjectionPreferences) {
        settings = value
        preferences.edit()
            .putInt("scale", value.scale)
            .putInt("fps", value.fps)
            .putBoolean("showFps", value.showFps)
            .putBoolean("diagnostics", value.showDiagnostics)
            .apply()
        projection.setScale(value.scale)
        session?.setFps(value.fps)
    }

    private fun applyProjectionBars() {
        if (Build.VERSION.SDK_INT >= 28) {
            val cutoutMode = when {
                !fullScreen -> relaxedCutoutMode
                Build.VERSION.SDK_INT >= 30 -> WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_ALWAYS
                else -> WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES
            }
            val attributes = window.attributes
            if (attributes.layoutInDisplayCutoutMode != cutoutMode) {
                attributes.layoutInDisplayCutoutMode = cutoutMode
                window.attributes = attributes
            }
        }
        val controller = WindowCompat.getInsetsController(window, window.decorView)
        if (fullScreen) {
            controller.systemBarsBehavior = WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
            controller.hide(WindowInsetsCompat.Type.systemBars())
        } else {
            controller.show(WindowInsetsCompat.Type.systemBars())
        }
    }

    private data class VideoUpdate(val frame: RemoteSession.Frame, val stats: RemoteSession.Stats)
}

internal enum class WorkspacePage { Connection, Settings }

internal data class ProjectionPreferences(
    val scale: Int = 2,
    val fps: Int = RemoteSession.HOST_FPS,
    val showFps: Boolean = false,
    val showDiagnostics: Boolean = false,
)

internal data class ProjectionDiagnostics(val area: String, val limit: Int, val stats: RemoteSession.Stats)
