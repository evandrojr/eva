package com.eva.mvp.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/** Paleta calma, alto contraste e alvos grandes para Dona Zete. */
object EvaColors {
    val Background = Color(0xFFF7F4EF)
    val Surface = Color(0xFFFFFFFF)
    val Primary = Color(0xFF1E4E5F)
    val OnPrimary = Color(0xFFFFFFFF)
    val Danger = Color(0xFFB3261E)
    val OnDanger = Color(0xFFFFFFFF)
    val Warning = Color(0xFF8A5300)
    val OnWarning = Color(0xFFFFFFFF)
    val Muted = Color(0xFF5C666B)
    val Ok = Color(0xFF1B5E20)
}

val BodySize = 20.sp
val TitleSize = 26.sp
val BigButtonTextSize = 24.sp

@Composable
fun SectionTitle(text: String, modifier: Modifier = Modifier) {
    Text(
        text = text,
        fontSize = TitleSize,
        fontWeight = FontWeight.Bold,
        color = EvaColors.Primary,
        modifier = modifier.semantics { heading() },
    )
}

@Composable
fun BodyText(text: String, modifier: Modifier = Modifier, size: androidx.compose.ui.unit.TextUnit = BodySize) {
    Text(text = text, fontSize = size, color = Color(0xFF20272B), lineHeight = size * 1.3f, modifier = modifier)
}

@Composable
fun MutedText(text: String, modifier: Modifier = Modifier, size: androidx.compose.ui.unit.TextUnit = 18.sp) {
    Text(text = text, fontSize = size, color = EvaColors.Muted, lineHeight = size * 1.35f, modifier = modifier)
}

@Composable
fun EvaCard(
    modifier: Modifier = Modifier,
    content: @Composable ColumnScope.() -> Unit,
) {
    Card(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(16.dp),
        colors = CardDefaults.cardColors(containerColor = EvaColors.Surface),
        elevation = CardDefaults.cardElevation(defaultElevation = 2.dp),
    ) {
        Column(modifier = Modifier.padding(20.dp), verticalArrangement = Arrangement.spacedBy(12.dp), content = content)
    }
}

@Composable
fun BigButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    containerColor: Color = EvaColors.Primary,
    contentColor: Color = EvaColors.OnPrimary,
    fontSize: androidx.compose.ui.unit.TextUnit = BigButtonTextSize,
    minHeight: androidx.compose.ui.unit.Dp = 64.dp,
    description: String? = null,
    enabled: Boolean = true,
) {
    Button(
        onClick = onClick,
        enabled = enabled,
        modifier = modifier
            .fillMaxWidth()
            .heightIn(min = minHeight)
            .semantics { if (description != null) contentDescription = description },
        shape = RoundedCornerShape(16.dp),
        colors = ButtonDefaults.buttonColors(containerColor = containerColor, contentColor = contentColor),
    ) {
        Text(text = text, fontSize = fontSize, fontWeight = FontWeight.Bold, textAlign = TextAlign.Center)
    }
}

@Composable
fun SecondaryButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
) {
    OutlinedButton(
        onClick = onClick,
        enabled = enabled,
        modifier = modifier.fillMaxWidth().heightIn(min = 56.dp),
        shape = RoundedCornerShape(14.dp),
    ) {
        Text(text = text, fontSize = BodySize, textAlign = TextAlign.Center)
    }
}

@Composable
fun SwitchRow(
    label: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
    description: String? = null,
) {
    Row(
        modifier = Modifier.fillMaxWidth().heightIn(min = 64.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Column(modifier = Modifier.weight(1f)) {
            BodyText(label)
            if (description != null) MutedText(description)
        }
        Switch(checked = checked, onCheckedChange = onCheckedChange, modifier = Modifier.size(56.dp, 40.dp))
    }
}

@Composable
fun LabeledField(
    label: String,
    value: String,
    onValueChange: (String) -> Unit,
    modifier: Modifier = Modifier,
    singleLine: Boolean = true,
    placeholder: String? = null,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(6.dp)) {
        MutedText(label)
        OutlinedTextField(
            value = value,
            onValueChange = onValueChange,
            singleLine = singleLine,
            placeholder = placeholder?.let { { Text(it, fontSize = 18.sp) } },
            textStyle = androidx.compose.material3.MaterialTheme.typography.bodyLarge.copy(fontSize = 20.sp),
            modifier = Modifier.fillMaxWidth().heightIn(min = 60.dp),
        )
    }
}

@Composable
fun Spacer16() = Spacer(modifier = Modifier.height(16.dp))

@Composable
fun StatusChip(text: String, ok: Boolean) {
    val color = if (ok) EvaColors.Ok else EvaColors.Warning
    Text(
        text = text,
        fontSize = 17.sp,
        fontWeight = FontWeight.SemiBold,
        color = color,
        modifier = Modifier.padding(vertical = 2.dp),
    )
}
