// GlobalDropdown.tsx
import { Dropdown, type DropdownProps } from 'antd';
import React from 'react';
import useMousePosition from '@/hooks/getMousePosition';

const setH= async (h:number)=>{
    await new Promise(resolve=>setTimeout(resolve,0))
    const el = document.querySelector<HTMLDivElement>('.ant-dropdown:not(.ant-dropdown-hidden)');
    if(el){ 
        el.style.setProperty('height', `${h - 70}px`, 'important')
    }
}
const GlobalDropdown: React.FC<DropdownProps> = (props) => {
    const { onOpenChange,placement, ...rest } = props;
    const handleOpenChange: DropdownProps['onOpenChange'] = (open, info) => {
        // 全局统一逻辑：埋点、日志、权限校验等
        const mousePosition = useMousePosition();
        if (open) {
            console.log(placement);
            switch (placement) {
                case 'top':
                    setH(mousePosition.distTop)
                    break;
                case 'bottom':
                    setH(mousePosition.distBottom)
                    break;
                case 'left':
                    setH(mousePosition.distTop>mousePosition.distBottom?mousePosition.distTop:mousePosition.distBottom)
                    break;
                case 'right':
                    setH(mousePosition.distTop>mousePosition.distLeft?mousePosition.distTop:mousePosition.distLeft)
                    break;
                case 'topRight':
                    setH(mousePosition.distTop)
                    break;
                case 'bottomRight':
                    setH(mousePosition.distBottom)
                    break;
                case 'topLeft':
                    setH(mousePosition.distTop)     
                    break;
                case 'bottomLeft':
                    setH(mousePosition.distBottom)
                    break;
                default:
                    break;
            }
        }
        onOpenChange?.(open, info);
    };

    return (
        <Dropdown {...rest} onOpenChange={handleOpenChange} />
    );
};

export default GlobalDropdown;
