import { registerNamespace, type Namespace } from '../translations';

/** Translation namespace for the reusable SessionsPanel (bot/CRM sessions). */
export const sessionsNs: Namespace = {
  pt: {
    'sessions.searchPlaceholder': 'Buscar sessão...',
    'sessions.filterAll': 'Todos os status',
    'sessions.select': 'Selecionar {name}',
    'sessions.selectAll': 'Selecionar todas',
    'sessions.clearSelection': 'Limpar seleção',
    'sessions.selectedCount': '{count} selecionada(s)',
    'sessions.deleteSelected': 'Excluir selecionadas',
    'sessions.empty': 'Nenhuma sessão.',
    'sessions.bulkTitle': 'Excluir sessões selecionadas',
    'sessions.bulkDescription':
      'As {count} sessões selecionadas serão excluídas. Esta ação não pode ser desfeita.',
    'sessions.bulkConfirm': 'Excluir',
  },
  en: {
    'sessions.searchPlaceholder': 'Search session...',
    'sessions.filterAll': 'All statuses',
    'sessions.select': 'Select {name}',
    'sessions.selectAll': 'Select all',
    'sessions.clearSelection': 'Clear selection',
    'sessions.selectedCount': '{count} selected',
    'sessions.deleteSelected': 'Delete selected',
    'sessions.empty': 'No sessions.',
    'sessions.bulkTitle': 'Delete selected sessions',
    'sessions.bulkDescription':
      'The {count} selected sessions will be deleted. This cannot be undone.',
    'sessions.bulkConfirm': 'Delete',
  },
  es: {
    'sessions.searchPlaceholder': 'Buscar sesión...',
    'sessions.filterAll': 'Todos los estados',
    'sessions.select': 'Seleccionar {name}',
    'sessions.selectAll': 'Seleccionar todas',
    'sessions.clearSelection': 'Limpiar selección',
    'sessions.selectedCount': '{count} seleccionada(s)',
    'sessions.deleteSelected': 'Eliminar seleccionadas',
    'sessions.empty': 'Ninguna sesión.',
    'sessions.bulkTitle': 'Eliminar sesiones seleccionadas',
    'sessions.bulkDescription':
      'Las {count} sesiones seleccionadas se eliminarán. Esta acción no se puede deshacer.',
    'sessions.bulkConfirm': 'Eliminar',
  },
  fr: {
    'sessions.searchPlaceholder': 'Rechercher une session...',
    'sessions.filterAll': 'Tous les statuts',
    'sessions.select': 'Sélectionner {name}',
    'sessions.selectAll': 'Tout sélectionner',
    'sessions.clearSelection': 'Effacer la sélection',
    'sessions.selectedCount': '{count} sélectionnée(s)',
    'sessions.deleteSelected': 'Supprimer la sélection',
    'sessions.empty': 'Aucune session.',
    'sessions.bulkTitle': 'Supprimer les sessions sélectionnées',
    'sessions.bulkDescription':
      'Les {count} sessions sélectionnées seront supprimées. Cette action est irréversible.',
    'sessions.bulkConfirm': 'Supprimer',
  },
};

registerNamespace(sessionsNs);
