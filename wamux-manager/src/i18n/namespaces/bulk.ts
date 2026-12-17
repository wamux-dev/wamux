import { registerNamespace, type Namespace } from '../translations';

/** Translation namespace for bulk instance actions (selection + confirmations). */
export const bulkNs: Namespace = {
  pt: {
    'bulk.select': 'Selecionar {name}',
    'bulk.connectSelected': 'Conectar selecionadas',
    'bulk.disconnectSelected': 'Desconectar selecionadas',
    'bulk.deleteSelected': 'Excluir selecionadas',
    'bulk.disconnectTitle': 'Desconectar instâncias selecionadas',
    'bulk.disconnectDescription':
      'As {count} instâncias selecionadas serão desconectadas do WhatsApp.',
    'bulk.deleteTitle': 'Excluir instâncias selecionadas',
    'bulk.deleteDescription':
      'As {count} instâncias selecionadas serão excluídas permanentemente. Esta ação não pode ser desfeita.',
    'bulk.confirmDisconnect': 'Desconectar',
    'bulk.confirmDelete': 'Excluir',
    'bulk.successSummary': '{count} de {total} concluídas',
    'bulk.failureSummary': '{count} falharam',
    'bulk.missingToken': '{count} sem token foram ignoradas',
  },
  en: {
    'bulk.select': 'Select {name}',
    'bulk.connectSelected': 'Connect selected',
    'bulk.disconnectSelected': 'Disconnect selected',
    'bulk.deleteSelected': 'Delete selected',
    'bulk.disconnectTitle': 'Disconnect selected instances',
    'bulk.disconnectDescription':
      'The {count} selected instances will be disconnected from WhatsApp.',
    'bulk.deleteTitle': 'Delete selected instances',
    'bulk.deleteDescription':
      'The {count} selected instances will be permanently deleted. This cannot be undone.',
    'bulk.confirmDisconnect': 'Disconnect',
    'bulk.confirmDelete': 'Delete',
    'bulk.successSummary': '{count} of {total} completed',
    'bulk.failureSummary': '{count} failed',
    'bulk.missingToken': '{count} without a token were skipped',
  },
  es: {
    'bulk.select': 'Seleccionar {name}',
    'bulk.connectSelected': 'Conectar seleccionadas',
    'bulk.disconnectSelected': 'Desconectar seleccionadas',
    'bulk.deleteSelected': 'Eliminar seleccionadas',
    'bulk.disconnectTitle': 'Desconectar instancias seleccionadas',
    'bulk.disconnectDescription':
      'Las {count} instancias seleccionadas se desconectarán de WhatsApp.',
    'bulk.deleteTitle': 'Eliminar instancias seleccionadas',
    'bulk.deleteDescription':
      'Las {count} instancias seleccionadas se eliminarán permanentemente. Esta acción no se puede deshacer.',
    'bulk.confirmDisconnect': 'Desconectar',
    'bulk.confirmDelete': 'Eliminar',
    'bulk.successSummary': '{count} de {total} completadas',
    'bulk.failureSummary': '{count} fallaron',
    'bulk.missingToken': '{count} sin token se omitieron',
  },
  fr: {
    'bulk.select': 'Sélectionner {name}',
    'bulk.connectSelected': 'Connecter la sélection',
    'bulk.disconnectSelected': 'Déconnecter la sélection',
    'bulk.deleteSelected': 'Supprimer la sélection',
    'bulk.disconnectTitle': 'Déconnecter les instances sélectionnées',
    'bulk.disconnectDescription':
      'Les {count} instances sélectionnées seront déconnectées de WhatsApp.',
    'bulk.deleteTitle': 'Supprimer les instances sélectionnées',
    'bulk.deleteDescription':
      'Les {count} instances sélectionnées seront définitivement supprimées. Cette action est irréversible.',
    'bulk.confirmDisconnect': 'Déconnecter',
    'bulk.confirmDelete': 'Supprimer',
    'bulk.successSummary': '{count} sur {total} terminées',
    'bulk.failureSummary': '{count} ont échoué',
    'bulk.missingToken': '{count} sans jeton ont été ignorées',
  },
};

registerNamespace(bulkNs);
