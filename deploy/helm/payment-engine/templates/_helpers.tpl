{{/*
Expand the name of the chart.
*/}}
{{- define "payment-engine.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
We truncate at 63 chars because some Kubernetes name fields are limited to this (by the DNS naming spec).
If release name contains chart name it will be used as a full name.
*/}}
{{- define "payment-engine.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "payment-engine.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Common labels
*/}}
{{- define "payment-engine.labels" -}}
helm.sh/chart: {{ include "payment-engine.chart" . }}
{{ include "payment-engine.selectorLabels" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/component: decision-engine
app.kubernetes.io/part-of: payment-authorization-system
{{- end }}

{{/*
Selector labels
*/}}
{{- define "payment-engine.selectorLabels" -}}
app.kubernetes.io/name: {{ include "payment-engine.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
Create the name of the service account to use
*/}}
{{- define "payment-engine.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "payment-engine.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{/*
Storage class name resolution
*/}}
{{- define "payment-engine.storageClass" -}}
{{- if .Values.global.storageClass }}
{{- .Values.global.storageClass }}
{{- else if .Values.state.persistence.storageClass }}
{{- .Values.state.persistence.storageClass }}
{{- else }}
{{- "default" }}
{{- end }}
{{- end }}

{{/*
Image repository with registry
*/}}
{{- define "payment-engine.image" -}}
{{- if .Values.global.imageRegistry }}
{{- printf "%s/%s:%s" .Values.global.imageRegistry .Values.image.repository (.Values.image.tag | default .Chart.AppVersion) }}
{{- else }}
{{- printf "%s/%s:%s" .Values.image.registry .Values.image.repository (.Values.image.tag | default .Chart.AppVersion) }}
{{- end }}
{{- end }}

{{/*
Performance tier annotation
*/}}
{{- define "payment-engine.performanceTier" -}}
{{- if .Values.engine.sloTargetP99Us }}
{{- if le (.Values.engine.sloTargetP99Us | int) 12000 }}
performance.payment-engine.io/tier: "p99-12ms"
{{- else if le (.Values.engine.sloTargetP99Us | int) 15000 }}
performance.payment-engine.io/tier: "p99-15ms"  
{{- else }}
performance.payment-engine.io/tier: "p99-standard"
{{- end }}
{{- end }}
{{- end }}

{{/*
Security level annotation
*/}}
{{- define "payment-engine.securityLevel" -}}
{{- if .Values.security.tls.enabled }}
{{- if .Values.security.vault.enabled }}
security.payment-engine.io/level: "high"
{{- else }}
security.payment-engine.io/level: "standard"
{{- end }}
{{- else }}
security.payment-engine.io/level: "basic"
{{- end }}
{{- end }}

{{/*
Generate TLS configuration
*/}}
{{- define "payment-engine.tlsConfig" -}}
{{- if .Values.security.tls.enabled }}
tls:
  enabled: true
  certPath: {{ .Values.security.tls.certPath | quote }}
  keyPath: {{ .Values.security.tls.keyPath | quote }}
  caPath: {{ .Values.security.tls.caPath | quote }}
{{- end }}
{{- end }}

{{/*
Generate Vault configuration
*/}}
{{- define "payment-engine.vaultConfig" -}}
{{- if .Values.security.vault.enabled }}
vault:
  enabled: true
  address: {{ .Values.security.vault.address | quote }}
  transitKeyName: {{ .Values.security.vault.transitKeyName | quote }}
{{- end }}
{{- end }}

{{/*
Generate Kafka configuration for audit
*/}}
{{- define "payment-engine.kafkaConfig" -}}
{{- if .Values.audit.enabled }}
audit:
  enabled: true
  kafka:
    brokers: {{ .Values.audit.kafka.brokers | quote }}
    topic: {{ .Values.audit.kafka.topic | quote }}
    batchSize: {{ .Values.audit.kafka.batchSize }}
    batchTimeoutMs: {{ .Values.audit.kafka.batchTimeoutMs }}
    compressionType: {{ .Values.audit.kafka.compressionType | quote }}
  hashChaining:
    enabled: {{ .Values.audit.hashChaining.enabled }}
    algorithm: {{ .Values.audit.hashChaining.algorithm | quote }}
{{- end }}
{{- end }}

{{/*
Resource limits and requests for performance optimization
*/}}
{{- define "payment-engine.resources" -}}
{{- if .Values.podTemplate.resources }}
resources:
  {{- if .Values.podTemplate.resources.limits }}
  limits:
    {{- if .Values.podTemplate.resources.limits.cpu }}
    cpu: {{ .Values.podTemplate.resources.limits.cpu | quote }}
    {{- end }}
    {{- if .Values.podTemplate.resources.limits.memory }}
    memory: {{ .Values.podTemplate.resources.limits.memory | quote }}
    {{- end }}
    {{- if .Values.podTemplate.resources.limits }}
    {{- range $key, $value := .Values.podTemplate.resources.limits }}
    {{- if not (has $key (list "cpu" "memory")) }}
    {{ $key }}: {{ $value | quote }}
    {{- end }}
    {{- end }}
    {{- end }}
  {{- end }}
  {{- if .Values.podTemplate.resources.requests }}
  requests:
    {{- if .Values.podTemplate.resources.requests.cpu }}
    cpu: {{ .Values.podTemplate.resources.requests.cpu | quote }}
    {{- end }}
    {{- if .Values.podTemplate.resources.requests.memory }}
    memory: {{ .Values.podTemplate.resources.requests.memory | quote }}
    {{- end }}
    {{- if .Values.podTemplate.resources.requests }}
    {{- range $key, $value := .Values.podTemplate.resources.requests }}
    {{- if not (has $key (list "cpu" "memory")) }}
    {{ $key }}: {{ $value | quote }}
    {{- end }}
    {{- end }}
    {{- end }}
  {{- end }}
{{- end }}
{{- end }}