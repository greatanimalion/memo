// @ts-nocheck
// OpenReel UI 组件入口。
// 说明：本包所有组件已改为基于 antd 的实现（原 shadcn/radix 实现已删除），
// 对外导出的组件名与调用方式保持不变，业务代码无需改动。
export { cn } from "./lib/utils"
export { Badge } from "./components/badge"

export { Alert, AlertTitle, AlertDescription } from "./components/alert"
export { Button, buttonVariants } from "./components/button"
export { Card } from "./components/card"
export { Checkbox } from "./components/checkbox"
export { RadioGroup, RadioGroupItem } from "./components/radio-group"
export { ColorPicker } from "./components/color-picker"
export { Collapsible, CollapsibleTrigger, CollapsibleContent } from "./components/collapsible"
export {
  ContextMenu,
  ContextMenuTrigger,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuCheckboxItem,
  ContextMenuRadioItem,
  ContextMenuLabel,
  ContextMenuSeparator,
  ContextMenuShortcut,
  ContextMenuSub,
  ContextMenuSubContent,
  ContextMenuSubTrigger,
  ContextMenuRadioGroup,
} from "./components/context-menu"
export {
  Dialog,
  DialogClose,
  DialogContent,
  DialogHeader,
  DialogFooter,
  DialogTitle,
  DialogDescription,
} from "./components/dialog"
export {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuCheckboxItem,
  DropdownMenuRadioItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuShortcut,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuRadioGroup,
} from "./components/dropdown-menu"
export { Input } from "./components/input"
export { Label } from "./components/label"
export { Popover, PopoverTrigger, PopoverContent } from "./components/popover"
export { Progress } from "./components/progress"
export { Spinner } from "./components/spinner"
export {
  Select,
  SelectGroup,
  SelectValue,
  SelectTrigger,
  SelectContent,
  SelectLabel,
  SelectItem,
} from "./components/select"
export { ScrollArea, ScrollBar } from "./components/scroll-area"
export { Slider } from "./components/slider"
export { Switch } from "./components/switch"
export { Tabs, TabsList, TabsTrigger, TabsContent } from "./components/tabs"
export { ToggleGroup, ToggleGroupItem } from "./components/toggle-group"
export { Tooltip, TooltipTrigger, TooltipContent, TooltipProvider } from "./components/tooltip"

export { Textarea } from "./components/textarea"
