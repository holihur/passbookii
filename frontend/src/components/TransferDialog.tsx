import * as React from 'react'
import { AlertTriangle, FileJson, FileSpreadsheet, Loader2, Lock, Upload } from 'lucide-react'

import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select } from '@/components/ui/select'
import { useToast } from '@/components/ui/toast'
import { useI18n } from '@/i18n'
import { api } from '@/lib/api'
import { errorMessage } from '@/lib/errors'

interface TransferDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onImported: () => void
}

function download(filename: string, content: string, mime: string) {
  const blob = new Blob([content], { type: mime || 'text/plain' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  a.click()
  URL.revokeObjectURL(url)
}

export function TransferDialog({ open, onOpenChange, onImported }: TransferDialogProps) {
  const { toast } = useToast()
  const { t } = useI18n()

  const [busy, setBusy] = React.useState<string | null>(null)
  const [exportPass, setExportPass] = React.useState('')
  const [importFormat, setImportFormat] = React.useState('auto')
  const [importPass, setImportPass] = React.useState('')
  const [fileName, setFileName] = React.useState('')
  const [fileContent, setFileContent] = React.useState('')
  const [error, setError] = React.useState<string | null>(null)
  const [result, setResult] = React.useState<string | null>(null)

  React.useEffect(() => {
    if (!open) return
    setExportPass('')
    setImportFormat('auto')
    setImportPass('')
    setFileName('')
    setFileContent('')
    setError(null)
    setResult(null)
  }, [open])

  const doExport = async (format: 'json' | 'csv' | 'encrypted') => {
    if (format === 'encrypted' && exportPass.length < 8) {
      setError(t('transfer.passphraseTooShort'))
      return
    }
    setBusy(format)
    setError(null)
    setResult(null)
    try {
      const res = await api.exportVault(format, format === 'encrypted' ? exportPass : undefined)
      download(res.filename, res.content, res.mime)
      setResult(t('transfer.exportedTo', { n: res.count, file: res.filename }))
      toast({ title: t('transfer.exportDone'), description: t('vault.count', { n: res.count }), variant: 'success' })
    } catch (err) {
      setError(errorMessage(err, t, 'transfer.exportFailed'))
    } finally {
      setBusy(null)
    }
  }

  const onFile = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file) return
    setFileName(file.name)
    setError(null)
    setResult(null)
    const reader = new FileReader()
    reader.onload = () => setFileContent(String(reader.result ?? ''))
    reader.onerror = () => setError(t('transfer.readFailed'))
    reader.readAsText(file)
  }

  const doImport = async () => {
    if (!fileContent) {
      setError(t('transfer.chooseFile'))
      return
    }
    setBusy('import')
    setError(null)
    setResult(null)
    try {
      const res = await api.importVault({
        format: importFormat,
        content: fileContent,
        passphrase: importPass || undefined,
      })
      setResult(t('transfer.importedCount', { n: res.imported, total: res.total }))
      toast({ title: t('transfer.importDone'), description: t('vault.count', { n: res.imported }), variant: 'success' })
      onImported()
    } catch (err) {
      setError(errorMessage(err, t, 'transfer.importFailed'))
    } finally {
      setBusy(null)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] max-w-2xl overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{t('vault.transfer')}</DialogTitle>
          <DialogDescription>{t('transfer.body')}</DialogDescription>
        </DialogHeader>

        {/* Export */}
        <section className="space-y-3">
          <h3 className="text-sm font-semibold">{t('transfer.export')}</h3>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            <Button variant="outline" onClick={() => doExport('json')} disabled={busy !== null}>
              {busy === 'json' ? <Loader2 className="h-4 w-4 animate-spin" /> : <FileJson className="h-4 w-4" />}
              {t('transfer.exportJson')}
            </Button>
            <Button variant="outline" onClick={() => doExport('csv')} disabled={busy !== null}>
              {busy === 'csv' ? <Loader2 className="h-4 w-4 animate-spin" /> : <FileSpreadsheet className="h-4 w-4" />}
              {t('transfer.exportCsv')}
            </Button>
          </div>
          <div className="flex flex-col gap-2 sm:flex-row">
            <Input
              type="password"
              value={exportPass}
              onChange={(e) => setExportPass(e.target.value)}
              placeholder={t('transfer.passphrasePlaceholder')}
              autoComplete="new-password"
            />
            <Button onClick={() => doExport('encrypted')} disabled={busy !== null} className="shrink-0">
              {busy === 'encrypted' ? <Loader2 className="h-4 w-4 animate-spin" /> : <Lock className="h-4 w-4" />}
              {t('transfer.encryptedExport')}
            </Button>
          </div>
          <p className="flex items-start gap-2 rounded-md border border-amber-500/40 bg-amber-500/10 p-2.5 text-xs text-amber-700 dark:text-amber-400">
            <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
            {t('transfer.warning')}
          </p>
        </section>

        <div className="border-t" />

        {/* Import */}
        <section className="space-y-3">
          <h3 className="text-sm font-semibold">{t('transfer.import')}</h3>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="import-format">{t('transfer.format')}</Label>
              <Select id="import-format" value={importFormat} onChange={(e) => setImportFormat(e.target.value)}>
                <option value="auto">{t('transfer.autoDetect')}</option>
                <option value="json">{t('transfer.formatJson')}</option>
                <option value="csv">{t('transfer.formatCsv')}</option>
                <option value="encrypted">{t('transfer.encryptedBackup')}</option>
              </Select>
            </div>
            <div className="space-y-2">
              <Label htmlFor="import-pass">{t('transfer.passphraseForBackup')}</Label>
              <Input
                id="import-pass"
                type="password"
                value={importPass}
                onChange={(e) => setImportPass(e.target.value)}
                placeholder={t('transfer.decryptPassphrase')}
                autoComplete="off"
              />
            </div>
          </div>

          <Input
            type="file"
            accept=".json,.csv,.txt,application/json,text/csv"
            onChange={onFile}
            className="cursor-pointer file:me-3 file:cursor-pointer file:rounded file:border-0 file:bg-secondary file:px-2 file:py-1 file:text-xs"
          />
          {fileName ? <p className="text-xs text-muted-foreground">{t('transfer.selected', { name: fileName })}</p> : null}

          <Button onClick={doImport} disabled={busy !== null || !fileContent} className="w-full">
            {busy === 'import' ? <Loader2 className="h-4 w-4 animate-spin" /> : <Upload className="h-4 w-4" />}
            {t('transfer.startImport')}
          </Button>
        </section>

        {result ? <p className="text-sm text-emerald-600 dark:text-emerald-400">{result}</p> : null}
        {error ? <p className="text-sm text-destructive">{error}</p> : null}
      </DialogContent>
    </Dialog>
  )
}
