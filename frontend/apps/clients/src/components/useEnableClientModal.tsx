import { useModal } from "@moh-sso/framework";

import { EnableClientModal } from "./EnableClientModal";

type OpenEnableClientModalArgs = {
  clientName: string;
  clientCount?: number;
  enabled: boolean;
  onConfirm: () => Promise<void> | void;
};

export function useEnableClientModal() {
  const { openModal, closeModal } = useModal();

  function openEnableClientModal({
    clientName,
    clientCount = 1,
    enabled,
    onConfirm,
  }: OpenEnableClientModalArgs) {
    const plural = clientCount > 1 ? "s" : "";
    openModal({
      title: enabled ? `Disable client${plural}` : `Enable client${plural}`,
      size: "sm",
      content: (
        <EnableClientModal
          clientName={clientName}
          clientCount={clientCount}
          enabled={enabled}
          onConfirm={async () => {
            await onConfirm();
            closeModal();
          }}
          onCancel={closeModal}
        />
      ),
      onClose: closeModal,
    });
  }

  return { openEnableClientModal };
}
