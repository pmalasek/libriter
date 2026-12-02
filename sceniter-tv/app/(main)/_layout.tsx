import { isTV } from '@/lib/device'
import { MainLayoutPhone } from '@/layouts/MainLayoutPhone'
import { MainLayoutTV } from '@/layouts/MainLayoutTV'

/** Hlavní sekce: na televizi s bočním menu, na telefonu se spodní lištou. */
export default isTV ? MainLayoutTV : MainLayoutPhone
