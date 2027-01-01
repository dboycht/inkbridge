package com.inkbridge.android

import android.os.Build
import android.view.inputmethod.EditorInfo
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.InterceptPlatformTextInput
import androidx.compose.ui.platform.PlatformTextInputInterceptor
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.viewinterop.AndroidView
import kotlinx.coroutines.launch

private val LightColors = lightColorScheme(
    primary = Color(0xFF176A55),
    primaryContainer = Color(0xFFA2F2D8),
    onPrimaryContainer = Color(0xFF002118),
    secondary = Color(0xFF4B635B),
    secondaryContainer = Color(0xFFCDE9DE),
    onSecondaryContainer = Color(0xFF082019),
    surface = Color(0xFFF6FAF8),
    surfaceContainer = Color(0xFFEAF0ED),
    surfaceContainerLow = Color(0xFFF0F6F3),
    onSurface = Color(0xFF18201D),
    onSurfaceVariant = Color(0xFF3F4944),
    outline = Color(0xFF707D76),
    outlineVariant = Color(0xFFBECAC2),
)

private val DarkColors = darkColorScheme(
    primary = Color(0xFF86D6BD),
    onPrimary = Color(0xFF00382B),
    primaryContainer = Color(0xFF00513F),
    onPrimaryContainer = Color(0xFFA2F2D8),
    secondary = Color(0xFFB1CCC2),
    secondaryContainer = Color(0xFF334B42),
    onSecondaryContainer = Color(0xFFCDE9DE),
    surface = Color(0xFF101513),
    surfaceContainer = Color(0xFF1D2420),
    surfaceContainerLow = Color(0xFF171D1A),
    onSurface = Color(0xFFDDE5E0),
    onSurfaceVariant = Color(0xFFBECAC2),
    outline = Color(0xFF8A978F),
    outlineVariant = Color(0xFF3F4944),
)

@Composable
internal fun InkBridgeTheme(content: @Composable () -> Unit) {
    val dark = isSystemInDarkTheme()
    val context = LocalContext.current
    val colorScheme = when {
        Build.VERSION.SDK_INT >= 31 && dark -> dynamicDarkColorScheme(context)
        Build.VERSION.SDK_INT >= 31 -> dynamicLightColorScheme(context)
        dark -> DarkColors
        else -> LightColors
    }
    MaterialTheme(colorScheme = colorScheme, content = content)
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun InkBridgeWorkspace(
    page: WorkspacePage,
    backProgress: Float,
    onPage: (WorkspacePage) -> Unit,
    address: String,
    invalidAddress: Boolean,
    onAddress: (String) -> Unit,
    status: Int,
    onConnect: () -> Unit,
    preferences: ProjectionPreferences,
    onChange: (ProjectionPreferences) -> Unit,
) {
    val keyboardOpen = WindowInsets.ime.getBottom(LocalDensity.current) > 0
    val focus = LocalFocusManager.current
    val navigate: (WorkspacePage) -> Unit = {
        focus.clearFocus()
        onPage(it)
    }
    val connect: () -> Unit = {
        focus.clearFocus()
        onConnect()
    }

    Scaffold(
        containerColor = MaterialTheme.colorScheme.surface,
        contentWindowInsets = WindowInsets.safeDrawing,
        topBar = {
            TopAppBar(
                title = { Text(stringResource(R.string.app_name)) },
                navigationIcon = {
                    Icon(
                        painterResource(R.drawable.ic_inkbridge),
                        contentDescription = null,
                        tint = Color.Unspecified,
                        modifier = Modifier.padding(start = 16.dp, end = 4.dp).size(34.dp),
                    )
                },
            )
        },
        bottomBar = {
            if (!keyboardOpen) NavigationBar {
                NavigationBarItem(
                    selected = page == WorkspacePage.Connection,
                    onClick = { navigate(WorkspacePage.Connection) },
                    icon = { Icon(painterResource(R.drawable.ic_usb), contentDescription = null) },
                    label = { Text(stringResource(R.string.connection_tab)) },
                )
                NavigationBarItem(
                    selected = page == WorkspacePage.Settings,
                    onClick = { navigate(WorkspacePage.Settings) },
                    icon = { Icon(painterResource(R.drawable.ic_tune), contentDescription = null) },
                    label = { Text(stringResource(R.string.settings_tab)) },
                )
            }
        },
    ) { padding ->
        Box(Modifier.fillMaxSize().padding(padding).consumeWindowInsets(padding).imePadding()) {
            if (backProgress > 0f && page == WorkspacePage.Settings) {
                ConnectionScreen(address, invalidAddress, onAddress, status, connect, Modifier.clearAndSetSemantics { })
            }
            AnimatedContent(
                targetState = page,
                transitionSpec = {
                    val direction = if (targetState == WorkspacePage.Settings) 1 else -1
                    (slideInHorizontally(tween(230)) { direction * it / 8 } + fadeIn(tween(210))) togetherWith
                        (slideOutHorizontally(tween(200)) { -direction * it / 8 } + fadeOut(tween(150)))
                },
                modifier = Modifier.fillMaxSize().graphicsLayer {
                    alpha = 1f - backProgress
                    translationX = size.width * backProgress * 0.06f
                },
                label = "workspace page",
            ) { destination ->
                when (destination) {
                    WorkspacePage.Connection -> ConnectionScreen(address, invalidAddress, onAddress, status, connect)
                    WorkspacePage.Settings -> PageColumn {
                        Text(
                            stringResource(R.string.settings),
                            style = MaterialTheme.typography.headlineMedium,
                            modifier = Modifier.padding(bottom = 4.dp),
                        )
                        SettingsControls(preferences, onChange)
                    }
                }
            }
        }
    }
}

@Composable
private fun PageColumn(modifier: Modifier = Modifier, maxContentWidth: Dp = 640.dp, content: @Composable () -> Unit) {
    Box(modifier.fillMaxSize().background(MaterialTheme.colorScheme.surface), contentAlignment = Alignment.TopCenter) {
        Column(
            modifier = Modifier.widthIn(max = maxContentWidth).fillMaxWidth().verticalScroll(rememberScrollState())
                .padding(horizontal = 20.dp, vertical = 20.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) { content() }
    }
}

@Composable
private fun ConnectionScreen(
    address: String,
    invalidAddress: Boolean,
    onAddress: (String) -> Unit,
    status: Int,
    onConnect: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val connecting = status == R.string.connecting
    val connectionError = status.takeUnless { it == R.string.disconnected || connecting }
    PageColumn(modifier, maxContentWidth = 800.dp) {
        BoxWithConstraints(Modifier.fillMaxWidth()) {
            val headerStatus = if (connectionError == null) status else R.string.disconnected
            if (maxWidth >= 600.dp) {
                Row(horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                    ConnectionOverview(headerStatus, Modifier.weight(0.9f))
                    ConnectionForm(address, invalidAddress, onAddress, connecting, connectionError, onConnect, Modifier.weight(1.1f))
                }
            } else {
                Column(verticalArrangement = Arrangement.spacedBy(16.dp)) {
                    ConnectionOverview(headerStatus, Modifier.fillMaxWidth())
                    ConnectionForm(address, invalidAddress, onAddress, connecting, connectionError, onConnect, Modifier.fillMaxWidth())
                }
            }
        }
    }
}

@Composable
private fun ConnectionOverview(status: Int, modifier: Modifier = Modifier) {
    Card(
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.primaryContainer),
        shape = MaterialTheme.shapes.extraLarge,
        modifier = modifier,
    ) {
        Column(Modifier.padding(20.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Surface(shape = CircleShape, color = MaterialTheme.colorScheme.surface.copy(alpha = 0.85f)) {
                Icon(
                    painterResource(R.drawable.ic_usb),
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.primary,
                    modifier = Modifier.padding(12.dp).size(24.dp),
                )
            }
            Text(stringResource(R.string.usb_projection), style = MaterialTheme.typography.headlineMedium)
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Box(Modifier.size(7.dp).background(MaterialTheme.colorScheme.primary, CircleShape))
                Text(stringResource(status), style = MaterialTheme.typography.labelLarge)
            }
        }
    }
}

@Composable
private fun ConnectionForm(
    address: String,
    invalidAddress: Boolean,
    onAddress: (String) -> Unit,
    connecting: Boolean,
    connectionError: Int?,
    onConnect: () -> Unit,
    modifier: Modifier,
) {
    OutlinedCard(
        shape = MaterialTheme.shapes.extraLarge,
        colors = CardDefaults.outlinedCardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
        modifier = modifier,
    ) {
        Column(Modifier.padding(20.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
            Text(stringResource(R.string.connection_hint), style = MaterialTheme.typography.bodyMedium)
            ConnectionAddressField(address, onAddress, !connecting, invalidAddress, onConnect)
            if (connectionError != null) {
                Text(
                    stringResource(connectionError),
                    color = MaterialTheme.colorScheme.error,
                    style = MaterialTheme.typography.bodyMedium,
                )
            }
            Button(onClick = onConnect, modifier = Modifier.fillMaxWidth()) {
                Text(stringResource(if (connecting) R.string.disconnect else R.string.connect))
            }
        }
    }
}

@OptIn(ExperimentalComposeUiApi::class)
@Composable
private fun ConnectionAddressField(
    address: String,
    onAddress: (String) -> Unit,
    enabled: Boolean,
    invalidAddress: Boolean,
    onConnect: () -> Unit,
) {
    val privateInput = remember {
        PlatformTextInputInterceptor { request, next ->
            next.startInputMethod { info ->
                request.createInputConnection(info).also {
                    info.imeOptions = info.imeOptions or EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING
                }
            }
        }
    }
    InterceptPlatformTextInput(privateInput) {
        OutlinedTextField(
            value = address,
            onValueChange = onAddress,
            label = { Text(stringResource(R.string.address_hint)) },
            enabled = enabled,
            singleLine = true,
            isError = invalidAddress,
            supportingText = if (invalidAddress) ({ Text(stringResource(R.string.invalid_address)) }) else null,
            keyboardOptions = KeyboardOptions(
                keyboardType = KeyboardType.Uri,
                imeAction = ImeAction.Go,
                autoCorrectEnabled = false,
            ),
            keyboardActions = KeyboardActions(onGo = { onConnect() }),
            modifier = Modifier.fillMaxWidth(),
        )
    }
}

@Composable
internal fun ProjectionScreen(
    projection: ProjectionView,
    preferences: ProjectionPreferences,
    diagnostics: ProjectionDiagnostics?,
    backProgress: Float,
) {
    Box(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.surface)) {
        AndroidView(
            factory = { projection },
            modifier = Modifier.fillMaxSize().graphicsLayer { alpha = 1f - backProgress * 0.22f },
        )
        if (diagnostics != null && (preferences.showFps || preferences.showDiagnostics)) {
            Surface(
                modifier = Modifier.safeDrawingPadding().padding(8.dp),
                shape = MaterialTheme.shapes.medium,
                color = MaterialTheme.colorScheme.surfaceContainer.copy(alpha = 0.92f),
            ) {
                Column(Modifier.padding(horizontal = 12.dp, vertical = 8.dp)) {
                    val stats = diagnostics.stats
                    if (preferences.showFps) {
                        Text(stringResource(R.string.decoded, stats.fps()), style = MaterialTheme.typography.labelLarge)
                    }
                    if (preferences.showDiagnostics) {
                        Text(
                            stringResource(R.string.diagnostics, stats.receivedFps(), stats.mib(),
                                stats.decodeMs(), stats.skipped(), diagnostics.area),
                            style = MaterialTheme.typography.bodySmall,
                        )
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun ProjectionSettingsSheet(
    preferences: ProjectionPreferences,
    diagnostics: ProjectionDiagnostics?,
    onChange: (ProjectionPreferences) -> Unit,
    onDismiss: () -> Unit,
    onDisconnect: () -> Unit,
) {
    val sheet = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = sheet) {
        Column(
            Modifier.fillMaxWidth().padding(start = 20.dp, end = 20.dp, bottom = 12.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text(stringResource(R.string.settings), style = MaterialTheme.typography.headlineSmall)
            Column(
                Modifier.weight(1f, fill = false).verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(16.dp),
            ) {
                Card(modifier = Modifier.fillMaxWidth()) {
                    Text(
                        if (diagnostics == null) stringResource(R.string.connection_idle) else
                            stringResource(R.string.connection_details, diagnostics.area, diagnostics.limit, diagnostics.stats.mib()),
                        modifier = Modifier.padding(16.dp),
                        style = MaterialTheme.typography.bodyMedium,
                    )
                }
                SettingsControls(preferences, onChange)
            }
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                TextButton(onClick = onDisconnect) { Text(stringResource(R.string.disconnect)) }
                Button(onClick = { scope.launch { sheet.hide(); onDismiss() } }) { Text(stringResource(R.string.done)) }
            }
        }
    }
}

@Composable
private fun SettingsControls(preferences: ProjectionPreferences, onChange: (ProjectionPreferences) -> Unit) {
    var aboutOpen by remember { mutableStateOf(false) }
    val listColors = ListItemDefaults.colors(containerColor = Color.Transparent)

    OutlinedCard(modifier = Modifier.fillMaxWidth(), shape = MaterialTheme.shapes.large) {
        ChoiceRow(R.string.display_scale, R.string.scale_value, listOf(1, 2, 3, 4), preferences.scale) {
            onChange(preferences.copy(scale = it))
        }
        HorizontalDivider(Modifier.padding(horizontal = 16.dp))
        ChoiceRow(R.string.fps_limit, R.string.fps_value, listOf(30, 45, 60), preferences.fps) {
            onChange(preferences.copy(fps = it))
        }
    }
    OutlinedCard(modifier = Modifier.fillMaxWidth(), shape = MaterialTheme.shapes.large) {
        SwitchRow(R.string.show_fps, preferences.showFps) { onChange(preferences.copy(showFps = it)) }
        HorizontalDivider(Modifier.padding(horizontal = 16.dp))
        SwitchRow(R.string.show_diagnostics, preferences.showDiagnostics) {
            onChange(preferences.copy(showDiagnostics = it))
        }
    }
    OutlinedCard(modifier = Modifier.fillMaxWidth(), shape = MaterialTheme.shapes.large) {
        ListItem(
            headlineContent = { Text(stringResource(R.string.restore_defaults)) },
            colors = listColors,
            modifier = Modifier.clickable { onChange(ProjectionPreferences()) },
        )
        HorizontalDivider(Modifier.padding(horizontal = 16.dp))
        ListItem(
            headlineContent = { Text(stringResource(R.string.about)) },
            supportingContent = { Text(BuildConfig.VERSION_NAME) },
            colors = listColors,
            modifier = Modifier.clickable { aboutOpen = true },
        )
    }
    if (aboutOpen) {
        AlertDialog(
            onDismissRequest = { aboutOpen = false },
            title = { Text(stringResource(R.string.about)) },
            text = { Text(stringResource(R.string.about_content, BuildConfig.VERSION_NAME, BuildConfig.VERSION_CODE)) },
            confirmButton = { TextButton(onClick = { aboutOpen = false }) { Text(stringResource(R.string.done)) } },
        )
    }
}

@Composable
private fun ChoiceRow(titleId: Int, formatId: Int, options: List<Int>, selected: Int, onChange: (Int) -> Unit) {
    Column(Modifier.padding(horizontal = 16.dp, vertical = 12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(stringResource(titleId), style = MaterialTheme.typography.bodyLarge)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            options.forEach { option ->
                FilterChip(
                    selected = option == selected,
                    onClick = { onChange(option) },
                    label = { Text(stringResource(formatId, option)) },
                )
            }
        }
    }
}

@Composable
private fun SwitchRow(titleId: Int, checked: Boolean, onChange: (Boolean) -> Unit) {
    ListItem(
        headlineContent = { Text(stringResource(titleId)) },
        trailingContent = { Switch(checked = checked, onCheckedChange = null) },
        colors = ListItemDefaults.colors(containerColor = Color.Transparent),
        modifier = Modifier.toggleable(value = checked, role = Role.Switch, onValueChange = onChange),
    )
}
