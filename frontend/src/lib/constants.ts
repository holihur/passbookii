import {
  Briefcase,
  CreditCard,
  FileText,
  Globe,
  KeyRound,
  Mail,
  Server,
  ShoppingCart,
  Star,
  Terminal,
  User,
} from 'lucide-react'
import type { LucideIcon } from 'lucide-react'

export interface CategoryDef {
  id: string
  label: string
  icon: LucideIcon
}

export const CATEGORIES: CategoryDef[] = [
  { id: 'uncategorized', label: 'category.uncategorized', icon: KeyRound },
  { id: 'social', label: 'category.social', icon: User },
  { id: 'email', label: 'category.email', icon: Mail },
  { id: 'work', label: 'category.work', icon: Briefcase },
  { id: 'api', label: 'category.api', icon: Server },
  { id: 'secret', label: 'category.secret', icon: FileText },
  { id: 'finance', label: 'category.finance', icon: CreditCard },
  { id: 'shopping', label: 'category.shopping', icon: ShoppingCart },
  { id: 'development', label: 'category.development', icon: Terminal },
  { id: 'website', label: 'category.website', icon: Globe },
  { id: 'other', label: 'category.other', icon: Star },
]

export function categoryOf(id: string): CategoryDef {
  return CATEGORIES.find((c) => c.id === id) ?? CATEGORIES[CATEGORIES.length - 1]
}
