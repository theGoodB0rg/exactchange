package com.exactchange.approver

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import java.util.UUID

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            MaterialTheme(colorScheme = darkColorScheme()) { ApproverScreen() }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ApproverScreen() {
    var status by remember { mutableStateOf<Approver.KeyStatus?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    var target by remember { mutableStateOf("https://staging.example.com/webhook") }
    var nonce by remember { mutableStateOf(UUID.randomUUID().toString().take(8)) }
    var token by remember { mutableStateOf<String?>(null) }
    var verified by remember { mutableStateOf<Boolean?>(null) }

    LaunchedEffect(Unit) {
        try {
            status = Approver.ensureKey()
        } catch (e: Exception) {
            error = e.message ?: "could not create the device key"
        }
    }

    Scaffold(topBar = { TopAppBar(title = { Text("ExactChange Approver") }) }) { pad ->
        Column(
            Modifier
                .padding(pad)
                .padding(20.dp)
                .verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            Text(
                "This phone can approve an ExactChange test run. The approval key is " +
                    "created inside this device's secure hardware and never leaves it.",
                style = MaterialTheme.typography.bodyMedium,
            )

            error?.let {
                ElevatedCard {
                    Text(
                        "Key error: $it",
                        Modifier.padding(16.dp),
                        color = MaterialTheme.colorScheme.error,
                    )
                }
            }

            status?.let { s ->
                ElevatedCard {
                    Column(
                        Modifier.padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Text("Device approval key", style = MaterialTheme.typography.titleMedium)
                        val where = when {
                            s.strongBox -> "StrongBox — a dedicated secure chip"
                            s.inSecureHardware -> "the Trusted Execution Environment"
                            else -> "software (no secure hardware on this device)"
                        }
                        Text("Protected by: $where")
                        Text(
                            "Fingerprint: ${s.fingerprint}",
                            fontFamily = FontFamily.Monospace,
                            style = MaterialTheme.typography.bodySmall,
                        )
                    }
                }
            }

            OutlinedTextField(
                value = target,
                onValueChange = { target = it; token = null; verified = null },
                label = { Text("Target to approve") },
                modifier = Modifier.fillMaxWidth(),
            )
            OutlinedTextField(
                value = nonce,
                onValueChange = { nonce = it; token = null; verified = null },
                label = { Text("Run nonce (issued by the server)") },
                modifier = Modifier.fillMaxWidth(),
            )

            Button(
                onClick = {
                    try {
                        val t = Approver.approve(target, nonce)
                        token = t
                        verified = Approver.verify(target, nonce, t)
                    } catch (e: Exception) {
                        error = e.message ?: "could not sign"
                    }
                },
                enabled = status != null,
                modifier = Modifier.fillMaxWidth(),
            ) { Text("Approve this run") }

            token?.let { t ->
                ElevatedCard {
                    Column(
                        Modifier.padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Text("Approval token (signature)", style = MaterialTheme.typography.titleMedium)
                        SelectionContainer {
                            Text(
                                t,
                                fontFamily = FontFamily.Monospace,
                                style = MaterialTheme.typography.bodySmall,
                            )
                        }
                        when (verified) {
                            true -> Text(
                                "\u2713 Valid — signed in this device's secure hardware",
                                color = MaterialTheme.colorScheme.primary,
                            )
                            false -> Text(
                                "\u2717 Verification failed",
                                color = MaterialTheme.colorScheme.error,
                            )
                            null -> {}
                        }
                        Text(
                            "A server holding this device's public key can verify this " +
                                "token and allow the run — the private key never leaves the phone.",
                            style = MaterialTheme.typography.bodySmall,
                        )
                    }
                }
            }
        }
    }
}
