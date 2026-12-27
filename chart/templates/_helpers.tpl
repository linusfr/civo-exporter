{{- define "civo-exporter.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "civo-exporter.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- $name := default .Chart.Name .Values.nameOverride -}}
{{- if contains $name .Release.Name -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- define "civo-exporter.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{ include "civo-exporter.selectorLabels" . }}
{{- end -}}

{{- define "civo-exporter.selectorLabels" -}}
app.kubernetes.io/name: {{ include "civo-exporter.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{/* The Secret holding the Civo API key: the one you named, or the one the chart creates. */}}
{{- define "civo-exporter.secretName" -}}
{{- default (include "civo-exporter.fullname" .) .Values.existingSecret -}}
{{- end -}}

{{/* A duration of days (7d), hours (12h) or minutes (30m) in seconds, for comparisons in PromQL. */}}
{{- define "civo-exporter.seconds" -}}
{{- $n := trimSuffix "d" (trimSuffix "h" (trimSuffix "m" .)) | int -}}
{{- if hasSuffix "d" . }}{{ mul $n 86400 }}{{ else if hasSuffix "h" . }}{{ mul $n 3600 }}{{ else if hasSuffix "m" . }}{{ mul $n 60 }}{{ else }}{{ fail (printf "unsupported duration %q: use d, h or m" .) }}{{ end -}}
{{- end -}}
