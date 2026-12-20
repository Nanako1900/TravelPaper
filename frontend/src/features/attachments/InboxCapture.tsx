import { FilePickers } from './FilePickers'
import { UploadList } from './UploadList'
import { useInboxCapture } from './useInboxCapture'

/** A ready-made version: 拍一张 / 选文件 into the inbox, with the progress list under them. */
export function InboxCapture({ bookId, disabled = false }: { bookId: string; disabled?: boolean }) {
  const { capture, uploads } = useInboxCapture(bookId)
  return (
    <div className="flex flex-col gap-2">
      <FilePickers onFiles={capture} disabled={disabled} cameraVariant="primary" />
      <UploadList uploads={uploads} />
    </div>
  )
}
